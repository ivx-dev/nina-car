package carcore

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	nlog "github.com/nina-ai-dev/nina-core/log"

	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// THE CALENDAR REACHES THE PAGE AS THE CARD IS SERVED (at her pages' own door: the same node's answers and telling
// as over Theia): she looks at the calendar when she starts, and the page that is shown is told the list with its
// events and the account signed in, without asking; the Calendar panel's read is taken at once and its event comes
// on the same stream, with the days. CONTROL: served with no calendar, the same page is told nothing after its
// first state (TestWithNoIVICoreHerAgendaIsAnsweredAtHerOwnDoor reads its first state and the read's sentence).
func TestTheCalendarReachesThePageAsTheCardIsServed(t *testing.T) {
	g := newGoogle(t)
	g.events = func(string) (int, string) { return 200, weekItems }
	cal, _ := signIn(t, g, calScope, madeProject)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, cet)
	serveAgenda(ctx, nil, door, nil, make(chan nlog.Event), func() time.Time { return now }, func(string, map[string]any) {}, cal)

	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	of := metadata.AppendToOutgoingContext(ctx, "plugin", "13")
	c, done := context.WithTimeout(of, 10*time.Second)
	defer done()
	st, err := cc.NewStream(c, &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events", grpc.WaitForReady(true))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	st.CloseSend()
	next := func(what string) *np.PageEvent {
		t.Helper()
		e := &np.PageEvent{}
		if err := st.RecvMsg(e); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return e
	}
	var page struct {
		Account string
		Coming  []struct{ Kind, What string }
	}
	for i := 0; ; i++ { // its first state may be from before her look or after it: the one with the calendar comes
		e := next("the list with the calendar")
		page.Coming = nil
		if e.Name != "state" || json.Unmarshal(e.Body, &page) != nil {
			t.Fatalf("told %s %s", e.Name, e.Body)
		}
		if page.Account == "signedIn" {
			break
		}
		if i == 1 {
			t.Fatalf("the page was not told the calendar: %s", e.Body)
		}
	}
	if len(page.Coming) != 3 || page.Coming[0].Kind != "event" || page.Coming[0].What != "Fair" || page.Coming[1].What != "Night train" {
		t.Errorf("the list the page was told: %+v", page)
	}
	out := &np.PageAnswer{}
	if err := cc.Invoke(c, "/"+doorService+"/Call", &np.PageCall{Path: "/api/do", Body: []byte(`{"action":"calendar_read","arg":"{\"from\":\"2026-12-22\",\"days\":1}"}`)}, out); err != nil || out.Status != 200 {
		t.Fatalf("the panel's read: %v %+v", err, out)
	}
	var ev struct {
		Ev, Error string
		Events    []struct{ Date, Title string }
	}
	if e := next("the calendar's event"); e.Name != "ev" || json.Unmarshal(e.Body, &ev) != nil || ev.Ev != "calendar" || ev.Error != "" ||
		len(ev.Events) != 2 || ev.Events[0].Title != "Fair" || ev.Events[1].Title != "Dentist" {
		t.Fatalf("the calendar's event: %s %s", e.Name, e.Body)
	}
}
