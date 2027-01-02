package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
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
	serveAgenda(ctx, nil, door, nil, make(chan nlog.Event), func() time.Time { return now }, func(string, map[string]any) {}, cal, nil)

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
	e := next("the calendar's event")
	for with := ""; e.Name == "state"; e = next("the calendar's event") {
		// a page that came while she looked has the list with the calendar as its first state and is told that
		// change besides: the same state twice, and never a third
		if with != "" || json.Unmarshal(e.Body, &page) != nil || page.Account != "signedIn" {
			t.Fatalf("told once more: %s", e.Body)
		}
		with = string(e.Body)
	}
	if e.Name != "ev" || json.Unmarshal(e.Body, &ev) != nil || ev.Ev != "calendar" || ev.Error != "" ||
		len(ev.Events) != 2 || ev.Events[0].Title != "Fair" || ev.Events[1].Title != "Dentist" {
		t.Fatalf("the calendar's event: %s %s", e.Name, e.Body)
	}
}

// A CAR THAT STARTS BEFORE ITS NETWORK HAS ITS CALENDAR WHEN THE NETWORK COMES: Google does not answer her first two
// looks: the page is told the account unreachable, once; her loop looks again after one failure, then after two;
// the third look reads it, the page is told the events and the account signed in, and the loop is back at the
// usual wait. (The waits themselves: TestTheCalendarIsReadAgainSoonerAfterGoogleWasNotReached.)
func TestACarThatStartsBeforeItsNetworkHasItsCalendarWhenItComes(t *testing.T) {
	g := newGoogle(t)
	var mu sync.Mutex
	reads, asked := 0, []int{}
	g.events = func(string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		if reads++; reads <= 2 {
			return 503, `{}`
		}
		return 200, weekItems
	}
	cal, _ := signIn(t, g, calScope, madeProject)
	cal.wait = func(failures int) time.Duration {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, failures)
		if failures == 0 {
			return time.Hour
		}
		return 20 * time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, cet)
	serveAgenda(ctx, nil, door, nil, make(chan nlog.Event), func() time.Time { return now }, func(string, map[string]any) {}, cal, nil)
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	c, done := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "plugin", "13"), 10*time.Second)
	defer done()
	st, err := cc.NewStream(c, &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events", grpc.WaitForReady(true))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	st.CloseSend()
	var accounts []string
	for {
		e := &np.PageEvent{}
		if err := st.RecvMsg(e); err != nil {
			t.Fatalf("the page was told %v, then: %v", accounts, err)
		}
		var page struct {
			Account string
			Coming  []any
		}
		if e.Name != "state" || json.Unmarshal(e.Body, &page) != nil {
			t.Fatalf("told %s %s", e.Name, e.Body)
		}
		if a := fmt.Sprint(page.Account, "/", len(page.Coming)); len(accounts) == 0 || accounts[len(accounts)-1] != a {
			accounts = append(accounts, a)
		}
		if page.Account == "signedIn" {
			break
		}
	}
	// the page's first state is from before her first look or after it (and then the same may be told besides)
	if got := fmt.Sprint(accounts); got != "[unreachable/0 signedIn/3]" && got != "[notSignedIn/0 unreachable/0 signedIn/3]" {
		t.Errorf("the page was told %s", got)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		mu.Lock()
		got := fmt.Sprint(asked)
		mu.Unlock()
		if got == "[1 2 0]" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("her loop waited after %s failures in a row, want [1 2 0]", got)
		}
	}
}

// A CHANGE OF THE NETWORK READS A CALENDAR NOT REACHED AT ONCE: Google does not answer her first look, and her next
// wait is an hour; the network changes, Google answers, and she reads it within a moment, without a restart.
// CONTROL: before the change nothing more is read; and a change after a read that came reads nothing (the usual wait).
func TestAChangeOfTheNetworkReadsACalendarNotReachedAtOnce(t *testing.T) {
	g := newGoogle(t)
	var mu sync.Mutex
	reads, up := 0, false
	g.events = func(string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		reads++
		if !up {
			return 503, `{}`
		}
		return 200, weekItems
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return reads }
	cal, _ := signIn(t, g, calScope, madeProject)
	cal.wait = func(int) time.Duration { return time.Hour }
	w := &netWatch{}
	cal.changed = w.Changed()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, cet)
	serveAgenda(ctx, nil, nil, nil, make(chan nlog.Event), func() time.Time { return now }, func(string, map[string]any) {}, cal, nil)
	waitFor(t, "her first look", func() bool { return count() == 1 })
	time.Sleep(100 * time.Millisecond)
	if n := count(); n != 1 {
		t.Fatalf("CONTROL: %d reads before the hour's wait ended or the network changed", n)
	}
	mu.Lock()
	up = true
	mu.Unlock()
	w.tell()
	waitFor(t, "a read after the network changed", func() bool { return count() == 2 })
	time.Sleep(50 * time.Millisecond) // her loop is back at its wait, after a read that came
	w.tell()
	time.Sleep(100 * time.Millisecond)
	if n := count(); n != 2 {
		t.Fatalf("CONTROL: the calendar was reached, and a change of the network read it %d more times", n-2)
	}
}
