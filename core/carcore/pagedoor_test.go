package carcore

import (
	"context"
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/timers"

	ag "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_agenda"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// HER PAGES' OWN DOOR (a desktop's Nina Qt, no IVI Core): her settings page answered and told at the door as IVI Core
// has it, by the same answers (the car's three lists hold there too), and a page that is not hers here is named so.
func TestWithNoIVICoreHerSettingsPageIsAnsweredAtHerOwnDoor(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	a := &asked{status: 200, out: `{"facts":{"settings":{"dnd":{"on":false}}}}`}
	evs := make(chan map[string]any, 4)
	serveSettings(ctx, nil, door, a.call, func() (<-chan map[string]any, func()) { return evs, func() {} }, func(string, map[string]any) {}, false, nil, nil, nil)

	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	of := func(plugin string) context.Context {
		c, done := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "plugin", plugin), 5*time.Second)
		t.Cleanup(done)
		return c
	}
	call := func(plugin, path, body string) (*np.PageAnswer, error) {
		out := &np.PageAnswer{}
		err := cc.Invoke(of(plugin), "/"+doorService+"/Call", &np.PageCall{Path: path, Body: []byte(body)}, out, grpc.WaitForReady(true))
		return out, err
	}

	// what a car has: answered by her panel, as the page sent it
	ans, err := call("16", "/api/do", `{"action":"dnd","arg":"on"}`)
	if err != nil || ans.Status != 200 {
		t.Fatalf("dnd on: %v %+v", err, ans)
	}
	if len(a.calls) != 1 || a.calls[0][1] != "/api/do" || a.calls[0][2] != `{"action":"dnd","arg":"on"}` {
		t.Fatalf("her panel was asked %v", a.calls)
	}
	// what a car has not: 404 in her panel's form, and her panel not asked
	if ans, err = call("16", "/api/guest", `{"scope":"all"}`); err != nil || ans.Status != 404 || errorOf(t, ans.Body) != "not in the car" {
		t.Fatalf("guest: %v %+v", err, ans)
	}
	if len(a.calls) != 1 {
		t.Fatalf("her panel was asked what a car has not: %v", a.calls)
	}
	// a page that is not hers here, and one not named
	if _, err = call("99", "/api/state", ""); status.Code(err) != codes.NotFound {
		t.Fatalf("page 99: %v", err)
	}
	if err = cc.Invoke(ctx, "/"+doorService+"/Call", &np.PageCall{Path: "/api/state"}, &np.PageAnswer{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("no plugin named: %v", err)
	}

	// what her panel tells its pages: told at the door, numbered, as the page reads it
	s, err := cc.NewStream(of("16"), &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	s.CloseSend()
	time.Sleep(200 * time.Millisecond) // the door has the listener before the event comes
	evs <- map[string]any{"ev": "settings", "dnd": map[string]any{"on": true}}
	got := &np.PageEvent{}
	if err := s.RecvMsg(got); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if got.Plugin != settingsPageID || got.Number != 1 || got.Name != "ev" || json.Unmarshal(got.Body, &body) != nil || body["ev"] != "settings" {
		t.Fatalf("told %+v %s", got, got.Body)
	}
}

// IN A CAR WITHOUT PAGES THE DOOR IS NOT OPENED (ivx-controller's wire rule: no second door beside Theia in the car;
// since 27 December 2026 a car's door for her settings page alone is allowed by revisor's ruling (c'), IVX-HMI-DAY:
// TestACarsDoorCarriesHerSettingsPageAlone): without Pages her core has no pages' door and nothing of hers listens but
// her panel's socket; with Pages (a desktop's Nina Qt) the door is there, the owner's alone (0600), and answers her
// settings page.
func TestInACarHerPagesHaveNoDoorButTheia(t *testing.T) {
	home, rules := startHome(t), []string{shipped(t, true)}
	var run string
	runningWith(t, Options{Home: home, Rules: rules}, func(c *Car) {
		if c.pages != nil {
			t.Fatalf("a pages' door in a car: %+v", c.pages)
		}
		run = filepath.Dir(strings.TrimPrefix(c.opts.Grpc, "unix:"))
		if es, _ := os.ReadDir(run); len(es) != 1 || es[0].Name() != "core.sock" {
			t.Fatalf("her sockets in a car: %v", es)
		}
	})
	d, err := os.MkdirTemp("/tmp", "ncp")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	sock := filepath.Join(d, "pages.sock")
	runningWith(t, Options{Home: home, Rules: rules, Pages: "unix:" + sock}, func(c *Car) {
		if c.pages == nil {
			t.Fatal("no pages' door with Pages given")
		}
		if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("her pages' door: %v %v", fi, err)
		}
		conn, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(context.Background(), "plugin", "16"), 10*time.Second)
		defer cancel()
		var out np.PageAnswer
		if err := conn.Invoke(ctx, "/nina.car.pages.v1.Pages/Call", &np.PageCall{Path: "/api/state"}, &out); err != nil || out.Status != 200 {
			t.Fatalf("her settings page at the door: %v %d %s", err, out.Status, out.Body)
		}
		actx := metadata.AppendToOutgoingContext(context.Background(), "plugin", strconv.Itoa(agendaCardID))
		actx, acancel := context.WithTimeout(actx, 10*time.Second)
		defer acancel()
		if err := conn.Invoke(actx, "/nina.car.pages.v1.Pages/Call", &np.PageCall{Path: "/api/state"}, &out); err != nil {
			t.Fatalf("the Agenda is not on a desktop's door: %v", err)
		}
	})
}

// The door is a socket of this machine and nothing else: a port (as her panel may have in a test) is refused, and
// nothing listens there. CONTROL: a socket's path is taken.
func TestHerPagesDoorIsNeverAPort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, addr := range []string{"127.0.0.1:0", "localhost:47711", ":47711", "tcp:127.0.0.1:47711", "unix:", ""} {
		if l, err := newPageDoor().serve(ctx, addr); err == nil {
			l.Close()
			t.Errorf("her pages' door opened at %q", addr)
		} else if !strings.Contains(err.Error(), "a socket of this machine only") {
			t.Errorf("%q refused without saying why: %v", addr, err)
		}
	}
	sock := filepath.Join(t.TempDir(), "p.sock")
	if _, err := newPageDoor().serve(ctx, "unix:"+sock); err != nil {
		t.Fatalf("CONTROL: a socket: %v", err)
	}
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("CONTROL: the socket: %v %v", fi, err)
	}
}

// HER AGENDA AT HER OWN DOOR (a desktop's Nina Qt): its list is the page's state, told first on the stream in the form
// IVI Core gives it to the page (nothing signed in: an empty list and "notSignedIn"); what its panels ask is
// answered as in the car, the event the panel waits for told on the same stream; her notes refused in words.
func TestWithNoIVICoreHerAgendaIsAnsweredAtHerOwnDoor(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("her pages' door: %v %v", fi, err)
	}
	day := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	serveAgenda(ctx, nil, door, nil, make(chan nlog.Event), func() time.Time { return day }, func(string, map[string]any) {}, nil, nil)

	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	of := metadata.AppendToOutgoingContext(ctx, "plugin", "13")
	st, err := cc.NewStream(of, &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events", grpc.WaitForReady(true))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	st.CloseSend()
	next := func() *np.PageEvent {
		e := &np.PageEvent{}
		if err := st.RecvMsg(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	if e := next(); e.Name != "state" || e.Plugin != 13 || string(e.Body) != `{"account":"notSignedIn","coming":[],"more":0}` {
		t.Fatalf("its state first: %s %d %s", e.Name, e.Plugin, e.Body)
	}
	call := func(body string) *np.PageAnswer {
		out := &np.PageAnswer{}
		c, done := context.WithTimeout(of, 5*time.Second)
		defer done()
		if err := cc.Invoke(c, "/"+doorService+"/Call", &np.PageCall{Path: "/api/do", Body: []byte(body)}, out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if a := call(`{"action":"calendar_read","arg":"{\"days\":3}"}`); a.Status != 200 {
		t.Fatalf("its calendar read: %+v", a)
	}
	var ev struct {
		Ev, Error string
		Days      int
	}
	if e := next(); e.Name != "ev" || json.Unmarshal(e.Body, &ev) != nil || ev.Ev != "calendar" || ev.Days != 3 || ev.Error != noCalendarWords {
		t.Fatalf("the calendar's event: %s %s", e.Name, e.Body)
	}
	if a := call(`{"action":"notes_read"}`); a.Status != 404 || errorOf(t, a.Body) != noNotesWords {
		t.Fatalf("her notes: %+v", a)
	}
}

// The Agenda's state as IVI Core gives it to the page (ivx-hmi plugins/agenda AgendaInView::map): agendaPage is a
// second map of it, so both are held to one fixture (testdata/agenda-page.json): each case's state, given by the
// model's numbers, must come out as its page, key for key and word for word.
func TestTheAgendasStateIsThePagesAsIVICoreMapsIt(t *testing.T) {
	b, err := os.ReadFile("testdata/agenda-page.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name  string
			State json.RawMessage
			Page  json.RawMessage
		}
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Cases) == 0 {
		t.Fatalf("the fixture: %v", err)
	}
	for _, c := range f.Cases {
		st := &ag.AgendaState{}
		if err := protojson.Unmarshal(c.State, st); err != nil {
			t.Fatalf("%s: its state: %v", c.Name, err)
		}
		var got, want any
		_ = json.Unmarshal(agendaPage(st), &got)
		_ = json.Unmarshal(c.Page, &want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %s\nwant %s", c.Name, agendaPage(st), c.Page)
		}
	}
}

// WHAT IS COMING CHANGES WHILE ITS PAGE IS SHOWN AT THE DOOR: the page is told the whole list again, as the state it
// had first: what the list is made of in a car (her timers that have a time to come) with its kind's word and its
// time, the next first. CONTROL: an event of hers that is not of that list tells the page nothing.
func TestWithNoIVICoreWhatIsComingIsToldAgainWhenItChanges(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	kept := []timers.Item{{Number: 1, Text: "the eggs", At: at(1900)}}
	items := func() []timers.Item { mu.Lock(); defer mu.Unlock(); return append([]timers.Item(nil), kept...) }
	evs := make(chan nlog.Event, 4)
	serveAgenda(ctx, nil, door, items, evs, func() time.Time { return at(1000) }, func(string, map[string]any) {}, nil, nil)

	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	c, done := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "plugin", "13"), 5*time.Second)
	defer done()
	st, err := cc.NewStream(c, &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events", grpc.WaitForReady(true))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	st.CloseSend()
	state := func(what string) []any {
		t.Helper()
		e := &np.PageEvent{}
		if err := st.RecvMsg(e); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		var page struct{ Coming []any }
		if e.Name != "state" || e.Plugin != agendaCardID || json.Unmarshal(e.Body, &page) != nil {
			t.Fatalf("%s: %s %d %s", what, e.Name, e.Plugin, e.Body)
		}
		return page.Coming
	}
	first := state("its state first")
	if one, _ := first[0].(map[string]any); len(first) != 1 || one["kind"] != "timer" || one["what"] != "the eggs" || one["at"] != 1900.0 {
		t.Fatalf("its state first: %v", first)
	}
	evs <- nlog.Event{Stream: "sys"} // CONTROL: not of the list: nothing is told, the next state is the change's
	mu.Lock()
	kept = append(kept, timers.Item{Number: 2, Text: "call", At: at(1200)})
	mu.Unlock()
	evs <- nlog.Event{Stream: "timers"}
	then := state("after the change")
	if one, _ := then[0].(map[string]any); len(then) != 2 || one["what"] != "call" {
		t.Fatalf("after the change: %v", then)
	}
}

// A CAR'S DOOR (revisor's ruling (c'), 27 December 2026: Nina Qt's day and night, since her typed panel is fsttm-live's
// and has no appearance): with Pages and PagesGroup the socket is 0660 in that group, her settings page answers
// /api/appearance there, and no other page is on it: the Agenda (whose page a desktop's door carries) is refused.
func TestACarsDoorCarriesHerSettingsPageAlone(t *testing.T) {
	// a group of this process other than its first: a socket is made in the first, so only another shows the chown
	gids, _ := os.Getgroups()
	var g *user.Group
	for _, id := range gids {
		if id != os.Getgid() {
			if found, err := user.LookupGroupId(strconv.Itoa(id)); err == nil {
				g = found
				break
			}
		}
	}
	if g == nil {
		t.Skip("this process is in no second group")
	}
	home, rules := startHome(t), []string{shipped(t, true)}
	d, err := os.MkdirTemp("/tmp", "ncp")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	sock := filepath.Join(d, "pages.sock")
	runningWith(t, Options{Home: home, Rules: rules, Pages: "unix:" + sock, PagesGroup: g.Name}, func(c *Car) {
		fi, err := os.Stat(sock)
		if err != nil || fi.Mode().Perm() != 0o660 {
			t.Fatalf("a car's door: %v %v, want 0660", fi, err)
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || strconv.Itoa(int(st.Gid)) != g.Gid {
			t.Fatalf("a car's door's group is not %s", g.Name)
		}
		conn, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		call := func(plugin uint32, path, body string) (*np.PageAnswer, error) {
			ctx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(context.Background(), "plugin", strconv.Itoa(int(plugin))), 10*time.Second)
			defer cancel()
			var out np.PageAnswer
			err := conn.Invoke(ctx, "/nina.car.pages.v1.Pages/Call", &np.PageCall{Path: path, Body: []byte(body)}, &out)
			return &out, err
		}
		if out, err := call(settingsPageID, "/api/appearance", `{"do":"state"}`); err != nil || out.Status != 200 || string(out.Body) != `{"choice":"auto","daynight":""}` {
			t.Fatalf("her settings page's appearance at a car's door: %v %+v", err, out)
		}
		if out, err := call(agendaCardID, "/api/state", ""); err == nil {
			t.Fatalf("the Agenda is on a car's door: %+v", out)
		}
	})
	if _, err := newPageDoor().serve(context.Background(), ""); err == nil {
		t.Fatal("CONTROL: an empty address is taken")
	}
	bad := &pageDoor{pages: map[uint32]*doorPage{}, group: "no-such-group-nina"}
	if _, err := bad.serve(context.Background(), "unix:"+filepath.Join(d, "x.sock")); err == nil {
		t.Fatal("a group that is none was taken")
	}
}
