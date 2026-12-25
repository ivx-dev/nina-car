package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// Every task here is made up (ivx-controller's condition for the calendar, the tasks' too: "your tests' events are
// made up"); Google is the stand-in of calendar_test.go, the sign-in a made-up file.

var (
	tasksScopes = []string{"https://www.googleapis.com/auth/tasks"}
	bothScopes  = []string{"https://www.googleapis.com/auth/calendar.readonly", "https://www.googleapis.com/auth/tasks.readonly"}
)

const (
	madeLists = `{"items":[{"id":"L1","title":"My Tasks"},{"id":"L 2/x","title":" Trip "},{"id":"","title":"no id"},{"id":"L3","title":""}]}`
	// Google's order is not the list's: positions say it; "c1" belongs under "b"; one is done, one deleted, one hidden
	madeTasks = `{"items":[
		{"id":"c","title":"Third","position":"00000000000000000003","status":"needsAction"},
		{"id":"c1","title":"Under the second","parent":"b","position":"00000000000000000001","status":"needsAction"},
		{"id":"a","title":"  First  ","position":"00000000000000000001","status":"needsAction","due":"2026-12-28T00:00:00.000Z"},
		{"id":"d","title":"Done already","position":"00000000000000000000","status":"completed"},
		{"id":"e","title":"Deleted","position":"00000000000000000000","status":"needsAction","deleted":true},
		{"id":"f","title":"Hidden","position":"00000000000000000000","status":"needsAction","hidden":true},
		{"id":"b","title":"","position":"00000000000000000002","status":"needsAction"},
		{"id":"o","title":"Under one that is done","parent":"d","position":"00000000000000000009","status":"needsAction"},
		{"id":"","title":"no id","position":"0","status":"needsAction"}]}`
)

func tasksSaid(items []taskItem) string {
	var out []string
	for _, it := range items {
		out = append(out, fmt.Sprintf("%s|%s|%s|%v", it.ID, it.Title, it.Due, it.Done))
	}
	return strings.Join(out, " ; ")
}

// THE CAR'S TASKS ARE READ WITH ITS SIGN-IN (the owner, 24 December 2026: "From agenda we have also task and her
// notes ... Everything should work, but backend."; ivx-controller's orders: "the Google plugin's port (calendar,
// tasks)"): the account's lists, and the open tasks of the one asked for, in the list's own order, each under the
// one it belongs to; a task's day alone; the first list where none or an unknown one is asked. One access token
// serves the reads; the person's project carries them. Done, deleted and hidden ones are not there.
func TestTheCarsTasksAreReadWithItsSignIn(t *testing.T) {
	g := newGoogle(t)
	cal, _ := signIn(t, g, bothScopes, madeProject)
	g.lists = func() (int, string) { return 200, madeLists }
	asked := []string{}
	g.tasks = func(list string) (int, string) { asked = append(asked, list); return 200, madeTasks }
	lists, chosen, items, err := cal.tasks(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(lists); string(b) != `[{"id":"L1","title":"My Tasks"},{"id":"L 2/x","title":"Trip"},{"id":"L3","title":"(No title)"}]` {
		t.Errorf("the lists: %s", b)
	}
	if chosen != "L1" || strings.Join(asked, ",") != "L1" {
		t.Errorf("no list asked for: read %q (Google asked for %v), want the first", chosen, asked)
	}
	if got, want := tasksSaid(items), "a|First|2026-12-28|false ; b|(No title)||false ; c1|Under the second||false ; c|Third||false ; o|Under one that is done||false"; got != want {
		t.Errorf("the open tasks:\n got %s\nwant %s", got, want)
	}
	g.mu.Lock()
	q, h := g.tasksQuery, g.tasksHead
	g.mu.Unlock()
	if q.Get("showCompleted") != "false" || q.Get("maxResults") != fmt.Sprint(tasksMostRead) || h.Get("Authorization") != "Bearer "+madeAccess || h.Get("x-goog-user-project") != madeProject {
		t.Errorf("what Google was asked: %v, as %q for %q", q, h.Get("Authorization"), h.Get("x-goog-user-project"))
	}
	// a list by its id (one with a space and a slash in it), and one the account has not
	if _, chosen, _, err := cal.tasks(context.Background(), "L 2/x"); err != nil || chosen != "L 2/x" || asked[len(asked)-1] != "L 2/x" {
		t.Errorf("a list asked for by its id: read %q (Google asked for %v): %v", chosen, asked, err)
	}
	if _, chosen, _, err := cal.tasks(context.Background(), "gone"); err != nil || chosen != "L1" {
		t.Errorf("CONTROL: a list the account has not: read %q: %v, want the first", chosen, err)
	}
	if tokens, _ := g.asked(); tokens != 1 {
		t.Errorf("access tokens asked for three reads: %d", tokens)
	}
	// CONTROL: an account without a list
	g.lists = func() (int, string) { return 200, `{}` }
	n := len(asked)
	if lists, chosen, items, err := cal.tasks(context.Background(), ""); err != nil || len(lists) != 0 || chosen != "" || items == nil || len(items) != 0 || len(asked) != n {
		t.Errorf("CONTROL: no list: %v %q %v %v, Google asked for tasks %d times more", lists, chosen, items, err, len(asked)-n)
	}
}

// WITHOUT A SIGN-IN THAT GRANTS THEM THERE ARE NO TASKS, and Google is not asked: a sign-in for the calendar alone
// (which still has its calendar); the person's kept choice without tasks; no file; a file that is no sign-in.
// CONTROLS: a sign-in for the tasks alone has tasks and no calendar; a file of an older setup that names no scopes
// is tried (Google says).
func TestWithoutASignInThatGrantsThemThereAreNoTasks(t *testing.T) {
	g := newGoogle(t)
	g.lists = func() (int, string) { return 200, madeLists }
	read := func(c *googleCalendar) error {
		_, _, _, err := c.tasks(context.Background(), "")
		return err
	}
	cal, file := signIn(t, g, calScope, "")
	if err := read(cal); !errors.Is(err, errNoTasks) || err.Error() != "the sign-in did not grant the tasks" || cal.tasksSignedIn() || !cal.signedIn() {
		t.Errorf("a sign-in for the calendar alone: %v, tasks %v, calendar %v", err, cal.tasksSignedIn(), cal.signedIn())
	}
	writeSignIn(t, file, tasksScopes, "")
	if err := read(cal); err != nil || !cal.tasksSignedIn() || cal.signedIn() {
		t.Errorf("CONTROL: a sign-in for the tasks alone: %v, tasks %v, calendar %v", err, cal.tasksSignedIn(), cal.signedIn())
	}
	writeSignIn(t, file, nil, "")
	if err := read(cal); err != nil {
		t.Errorf("CONTROL: a file that names no scopes: %v, want Google asked", err)
	}
	_, _ = g.asked()
	g.mu.Lock()
	before := g.taskReads
	g.mu.Unlock()
	writeSignIn(t, file, bothScopes, "")
	services := strings.TrimSuffix(file, ".json") + "-services.json"
	os.WriteFile(services, []byte(`{"services":["calendar","photos"]}`), 0o600)
	if err := read(cal); !errors.Is(err, errNoTasks) || err.Error() != "the person's choice of services has no tasks" || !cal.signedIn() {
		t.Errorf("the person's choice without tasks: %v (calendar %v)", err, cal.signedIn())
	}
	os.WriteFile(services, []byte(`{"services":["tasks"]}`), 0o600)
	if !cal.tasksSignedIn() || cal.signedIn() {
		t.Errorf("CONTROL: the person's choice with tasks alone: tasks %v, calendar %v", cal.tasksSignedIn(), cal.signedIn())
	}
	os.Remove(services)
	os.WriteFile(file, []byte(`{"client_id":"`+madeClient+`"}`), 0o600)
	if err := read(cal); !errors.Is(err, errNoTasks) || err.Error() != string(noSignIn) {
		t.Errorf("a file that is no sign-in: %v", err)
	}
	os.Remove(file)
	if err := read(cal); !errors.Is(err, errNoTasks) || err.Error() != string(noSignInFile) || cal.tasksSignedIn() {
		t.Errorf("no file: %v", err)
	}
	g.mu.Lock()
	after := g.taskReads
	g.mu.Unlock()
	if after != before {
		t.Errorf("Google was asked for tasks %d times with nobody signed in for them", after-before)
	}
}

// NOTHING OF THE SIGN-IN AND NOTHING OF A TASK IS IN AN ERROR'S WORDS: the end asked, its status, one word of
// Google's own. An access token Google no longer takes is asked anew at the next read.
func TestNothingOfTheSignInIsInATasksErrorsWords(t *testing.T) {
	g := newGoogle(t)
	cal, _ := signIn(t, g, tasksScopes, madeProject)
	read := func() string {
		t.Helper()
		_, _, _, err := cal.tasks(context.Background(), "")
		if err == nil {
			t.Fatal("the read did not fail")
		}
		if w := hasMade(err.Error()); w != "" || strings.Contains(err.Error(), "Dentist") {
			t.Errorf("the error says %q of the sign-in or a task's words: %s", w, err)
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
	g.lists = func() (int, string) {
		return 403, `{"error":{"status":"PERMISSION_DENIED","message":"Bearer ` + madeAccess + ` on ` + madeProject + ` may not read Dentist"}}`
	}
	if got := read(); got != "google's tasks: 403 PERMISSION_DENIED" {
		t.Errorf("the lists refused: %q", got)
	}
	g.lists = func() (int, string) { return 200, madeLists }
	g.tasks = func(string) (int, string) { return 500, `<html>Bearer ` + madeAccess + ` Dentist</html>` }
	if got := read(); got != "google's tasks: 500 " {
		t.Errorf("the tasks failing: %q", got)
	}
	g.tasks = func(string) (int, string) { return 200, `not JSON, with ` + madeAccess }
	if got := read(); got != "google's tasks: 200 " {
		t.Errorf("an answer that is no JSON: %q", got)
	}
	tokens, _ := g.asked()
	g.tasks = func(string) (int, string) { return 401, `{"error":{"status":"UNAUTHENTICATED"}}` }
	if got := read(); got != "google's tasks: 401 UNAUTHENTICATED" {
		t.Errorf("the access token not taken: %q", got)
	}
	g.tasks = func(string) (int, string) { return 200, madeTasks }
	if _, _, _, err := cal.tasks(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if after, _ := g.asked(); after != tokens+1 {
		t.Errorf("after a token Google did not take, tokens asked anew: %d, want 1", after-tokens)
	}
	g.srv.Close()
	if got := read(); !strings.HasPrefix(got, "google's t") || strings.Contains(got, "127.0.0.1") {
		t.Errorf("Google not reached: %q", got)
	}
}

// THE TASKS PANEL IS ANSWERED WITH THE ACCOUNT'S LISTS AND ITS OPEN TASKS, in Live's form ({ev: "tasks", list, lists:
// [{id, title}], items: [{id, title, due, done}]}): the read is taken at once and the panel is told. Google failing:
// no tasks and the page's own sentence, the reason in her log. A task is not added and not ticked from a car:
// refused, Google not asked. Many long tasks: the event stays inside the page's bound and says there are more.
// Nothing of the sign-in and NOT A WORD OF A TASK is in her log. CONTROL: a sign-in for the calendar alone: the
// sentence of no task list, as before, for the read and for an add.
func TestTheTasksPanelIsAnsweredWithItsLists(t *testing.T) {
	g := newGoogle(t)
	cal, file := signIn(t, g, bothScopes, "")
	g.lists = func() (int, string) { return 200, madeLists }
	g.tasks = func(string) (int, string) { return 200, madeTasks }
	c, told, logged := panelCard(t, cal, time.Date(2026, 12, 22, 9, 0, 0, 0, cet))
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
	status, answer, e := do("tasks_read", `{"list":""}`)
	if status != 200 || answer["ok"] != true || e != nil || len(*told) != 1 {
		t.Fatalf("the read: %d %v, an event with the answer %v, told %d", status, answer, e, len(*told))
	}
	ev := (*told)[0]
	if ev["ev"] != "tasks" || ev["list"] != "L1" || ev["error"] != nil || ev["more"] != nil || len(ev["lists"].([]any)) != 3 {
		t.Errorf("the tasks' event: %v", ev)
	}
	var got []string
	for _, x := range ev["items"].([]any) {
		d := x.(map[string]any)
		got = append(got, fmt.Sprintf("%v %v %v", d["id"], d["title"], d["due"]))
	}
	if want := "a First 2026-12-28, b (No title) <nil>, c1 Under the second <nil>, c Third <nil>, o Under one that is done <nil>"; strings.Join(got, ", ") != want {
		t.Errorf("the panel's tasks:\n got %s\nwant %s", strings.Join(got, ", "), want)
	}
	if _, _, _ = do("tasks_read", `{"list":"L3"}`); len(*told) != 2 || (*told)[1]["list"] != "L3" {
		t.Errorf("another list asked for: %v", (*told)[len(*told)-1])
	}
	// a task is not added and not ticked from a car
	g.mu.Lock()
	reads := g.taskReads
	g.mu.Unlock()
	for _, a := range []string{"task_add", "task_done"} {
		if status, answer, e := do(a, `{"list":"L1","title":"Milk","id":"a"}`); status != 404 || answer["error"] != noTaskChange || e != nil || len(*told) != 2 {
			t.Errorf("%s: %d %v %v, told %d", a, status, answer, e, len(*told))
		}
	}
	g.mu.Lock()
	if g.taskReads != reads {
		t.Errorf("Google was asked when a task was added or ticked")
	}
	g.mu.Unlock()
	// Google failing
	g.tasks = func(string) (int, string) {
		return 503, `{"error":{"status":"UNAVAILABLE","message":"` + madeAccess + `"}}`
	}
	if _, _, _ = do("tasks_read", ""); len(*told) != 3 || (*told)[2]["error"] != tasksFailed || len((*told)[2]["items"].([]any)) != 0 {
		t.Errorf("Google failing: %v", (*told)[len(*told)-1])
	}
	if l := (*logged)[len(*logged)-1]; l != `agenda_tasks {"error":"google's tasks: 503 UNAVAILABLE","read":"panel"}` {
		t.Errorf("her log of it: %s", l)
	}
	// many long tasks: inside the page's bound
	g.tasks = func(string) (int, string) {
		var its []string
		for i := 0; i < tasksMostRead; i++ {
			its = append(its, fmt.Sprintf(`{"id":"id-%03d-%s","title":"Secretword %s","position":"%020d","status":"needsAction"}`, i, strings.Repeat("x", 200), strings.Repeat("é", 300), i))
		}
		return 200, `{"items":[` + strings.Join(its, ",") + `]}`
	}
	if _, _, _ = do("tasks_read", ""); len(*told) != 4 {
		t.Fatalf("many long tasks: told %d", len(*told))
	}
	if many := (*told)[3]; many["more"] != true || len(many["items"].([]any)) == 0 || len(many["items"].([]any)) >= tasksMostRead ||
		many["items"].([]any)[0].(map[string]any)["id"] != "id-000-"+strings.Repeat("x", 200) {
		t.Errorf("many long tasks: more %v, %d of them, the first %v", many["more"], len(many["items"].([]any)), many["items"].([]any)[0])
	}
	for _, x := range (*told)[3]["items"].([]any) { // and a title is cut, never inside a letter
		if title := x.(map[string]any)["title"].(string); len(title) > tasksWhat || !strings.HasSuffix(title, "é") || !strings.HasPrefix(title, "Secretword é") {
			t.Fatalf("a long title: %d bytes, %q", len(title), title)
		}
	}
	for _, l := range *logged {
		if w := hasMade(l); w != "" || strings.Contains(l, "First") || strings.Contains(l, "Third") || strings.Contains(l, "Secretword") || strings.Contains(l, "My Tasks") {
			t.Errorf("her log says %q of the sign-in, or a task's words: %s", w, l)
		}
	}
	// CONTROL: a sign-in for the calendar alone
	writeSignIn(t, file, calScope, "")
	for _, a := range []string{"tasks_read", "task_add"} {
		if status, _, e := do(a, `{"list":"shopping"}`); status != 200 || e == nil || !strings.Contains(string(e.Body), noTasksWords) || !strings.Contains(string(e.Body), `"list":"shopping"`) {
			t.Errorf("CONTROL: %s with no task list signed in, as before: %d %v", a, status, e)
		}
	}
}
