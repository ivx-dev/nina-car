package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/nina-ai-dev/nina-core/core"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// opened is her core's open cards for the page, as a test says them.
type opened struct {
	mu sync.Mutex
	vs []core.CardView
}

func (o *opened) open() []core.CardView {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]core.CardView(nil), o.vs...)
}
func (o *opened) set(vs ...core.CardView) { o.mu.Lock(); o.vs = vs; o.mu.Unlock() }

func confirmView(id, question string) core.CardView {
	return core.CardView{Card: "confirm:" + id, Generation: id, Kind: "confirm", Question: question, State: core.CardOpen, Opened: 10, Until: 130,
		Options: []core.CardOption{{ID: "yes", Label: "Yes, this once"}, {ID: "no", Label: "No"}}}
}

func cardsOf(t *testing.T, body []byte) []core.CardView {
	t.Helper()
	var st struct{ Cards []core.CardView }
	if err := json.Unmarshal(body, &st); err != nil || st.Cards == nil {
		t.Fatalf("the page's state is not {cards: […]}: %v %s", err, body)
	}
	return st.Cards
}

// HER QUESTIONS' PAGE (questionpage.go): a read gives the cards open now, each as her core views it, and nothing of a
// card is changed on the way; a card of several is not given (no screen of a car ticks). A press is given to her
// panel as the page sent it, byte for byte, and her panel's answer goes back as it is, her refusal too. EVERY OTHER
// action and path is 404 in her panel's form and HER PANEL IS NOT ASKED: the page is no second way to her settings.
func TestTheQuestionsPageGivesTheOpenCardsAndTakesOnlyAPress(t *testing.T) {
	o := &opened{}
	a := &asked{status: 200, out: `{"ok":true}`}
	var refused []map[string]any
	p := &questionPage{start: "s1", open: o.open, call: a.call, log: func(kind string, d map[string]any) {
		if kind == "page_refused" {
			refused = append(refused, d)
		}
	}}
	ctx := context.Background()
	if status, body := p.answer(ctx, "/api/cards", nil); status != 200 || string(body) != `{"cards":[]}` {
		t.Fatalf("nothing open: %d %s", status, body)
	}
	several := confirmView("q-2", "which of them")
	several.Multiple = true
	o.set(confirmView("q-1", "Shall I play the radio?"), several)
	status, body := p.answer(ctx, "/api/cards?x=1", nil)
	got := cardsOf(t, body)
	want, _ := json.Marshal(confirmView("q-1", "Shall I play the radio?"))
	if one, _ := json.Marshal(got[0]); status != 200 || len(got) != 1 || string(one) != string(want) {
		t.Fatalf("the open cards: %d %s", status, body)
	}
	if !strings.Contains(string(body), `"question":"Shall I play the radio?"`) || !strings.Contains(string(body), `"generation":"q-1"`) ||
		!strings.Contains(string(body), `"state":"open"`) || !strings.Contains(string(body), `{"id":"yes","label":"Yes, this once"}`) {
		t.Errorf("not in the form her panel's event has: %s", body)
	}
	// a press: to her panel as it came
	press := `{"action":"choice_answer","arg":"{\"card\":\"confirm:q-1\",\"generation\":\"q-1\",\"option\":\"yes\"}"}`
	if status, body := p.answer(ctx, "/api/do", []byte(press)); status != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("a press: %d %s", status, body)
	}
	if len(a.calls) != 1 || a.calls[0][0] != "POST" || a.calls[0][1] != "/api/do" || a.calls[0][2] != press {
		t.Fatalf("her panel was asked %v", a.calls)
	}
	// her panel's refusal (a card that is closed) goes back as she said it
	a.status, a.out = 400, `{"error":"that question is closed"}`
	if status, body := p.answer(ctx, "/api/do", []byte(press)); status != 400 || errorOf(t, body) != "that question is closed" {
		t.Errorf("her refusal: %d %s", status, body)
	}
	asks := len(a.calls)
	for _, c := range []struct{ path, body, why string }{
		{"/api/do", `{"action":"dnd","arg":"on"}`, "not in the car yet (dnd)"},
		{"/api/do", `{"action":"choice_tick","arg":"{}"}`, "not in the car yet (choice_tick)"},
		{"/api/do", `{"action":"persona","arg":"elio"}`, "not in the car yet (persona)"},
		{"/api/do", `no JSON`, "not in the car yet ()"},
		{"/api/do", ``, "not in the car"},
		{"/api/state", ``, "not in the car"},
		{"/api/prefs", `{"mic":true}`, "not in the car"},
		{"/api/cards", `{"cards":[]}`, "not in the car"},
		{"/api/recent", ``, "not in the car"},
	} {
		if status, body := p.answer(ctx, c.path, []byte(c.body)); status != 404 || errorOf(t, body) != c.why {
			t.Errorf("%s %s: %d %s, want 404 %q", c.path, c.body, status, body, c.why)
		}
	}
	if len(a.calls) != asks {
		t.Errorf("her panel was asked what the page may not ask: %v", a.calls[asks:])
	}
	if len(refused) != 9 {
		t.Errorf("her log has %d refusals of 9: %v", len(refused), refused)
	}
	// her panel not started yet: the page asks again
	p.call = func(context.Context, string, string, []byte) (int, []byte, error) {
		return 0, nil, context.DeadlineExceeded
	}
	if status, _ := p.answer(ctx, "/api/do", []byte(press)); status != 503 {
		t.Errorf("her panel not there: %d", status)
	}
}

// THE STATE IS TOLD WHOLE AT EACH CHANGE, NUMBERED: the first, then only when it is another: a card opened, one gone
// (answered, lapsed or withdrawn on the road: her core no longer has it open), the last gone. The same state again
// (her panel's event for a card that is not the page's, or said twice) tells nothing and takes no number. One too
// long for the pages' bound takes its number and is not sent: the page sees the gap and reads.
func TestTheQuestionsPageIsToldTheOpenCardsWholeAtEachChange(t *testing.T) {
	o := &opened{}
	p := &questionPage{start: "s1", open: o.open, log: func(string, map[string]any) {}}
	step := func(what string, number uint64, cards int) {
		t.Helper()
		m := p.news()
		if number == 0 {
			if m != nil {
				t.Fatalf("%s: told %d %s, want nothing", what, m.Number, m.Body)
			}
			return
		}
		if m == nil || m.Number != number || m.Name != "state" || m.Start != "s1" || m.Plugin != questionPageID || len(cardsOf(t, m.Body)) != cards {
			t.Fatalf("%s: told %+v, want number %d with %d cards", what, m, number, cards)
		}
	}
	step("the first, nothing open", 1, 0)
	step("nothing changed", 0, 0)
	o.set(confirmView("q-1", "Shall I play the radio?"))
	step("a card opened", 2, 1)
	step("her panel's event came twice", 0, 0)
	o.set(confirmView("q-1", "Shall I play the radio?"), confirmView("q-2", "Shall I open the window?"))
	step("a second", 3, 2)
	o.set(confirmView("q-2", "Shall I open the window?"))
	step("the first answered", 4, 1)
	long := confirmView("q-3", strings.Repeat("a long question ", pageBodyMost/16+1))
	o.set(long)
	step("one too long for the bound: its number is taken, nothing sent", 0, 0)
	o.set()
	step("the last gone: the number after the gap", 6, 0)
}

// AT HER PAGES' OWN DOOR (a desktop, no IVI Core): the page's state is told when its stream begins, and again when
// her panel says that a card changed and the open cards are others than before; an event of her panel's that is no
// card's tells nothing.
func TestAtHerOwnDoorTheQuestionsPageIsToldFromTheBeginning(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	o := &opened{}
	o.set(confirmView("q-1", "Shall I play the radio?"))
	a := &asked{status: 200, out: `{"ok":true}`}
	evs := make(chan map[string]any, 4)
	serveQuestions(ctx, nil, door, o.open, a.call, func() (<-chan map[string]any, func()) { return evs, func() {} }, func(string, map[string]any) {})
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	c, done := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "plugin", fmt.Sprint(questionPageID)), 10*time.Second)
	defer done()
	s, err := cc.NewStream(c, &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	s.CloseSend()
	next := func(what string, cards int) {
		t.Helper()
		got := &np.PageEvent{}
		if err := s.RecvMsg(got); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got.Name != "state" || len(cardsOf(t, got.Body)) != cards {
			t.Fatalf("%s: told %s %s, want %d cards", what, got.Name, got.Body, cards)
		}
	}
	next("when the stream begins", 1)
	time.Sleep(200 * time.Millisecond)
	evs <- map[string]any{"ev": "settings"} // no card's: nothing
	evs <- map[string]any{"ev": "card"}     // the first told by the node: the state as it is (the door's was its own)
	next("her panel's first card event", 1)
	o.set()
	evs <- map[string]any{"ev": "turn", "text": "yes"}
	evs <- map[string]any{"ev": "card"}
	next("the card answered", 0)
	out := &np.PageAnswer{}
	if err := cc.Invoke(c, "/"+doorService+"/Call", &np.PageCall{Path: "/api/cards"}, out); err != nil || out.Status != 200 || len(cardsOf(t, out.Body)) != 0 {
		t.Fatalf("a read at the door: %v %+v", err, out)
	}
}

// WITH HER REAL CORE, THE CAR'S REAL RULES AND HER REAL PANEL, the page as the switch serves it at her pages' own
// door: a question she asks while the car is parked is in the page's state, as her panel's card has it (yes and no,
// no standing yes); a press for another generation is refused with her panel's words and the question stays; a press
// of yes answers it ONCE, by her core, as a voice's yes does, and it is gone from the page; a question open when the
// car drives off is gone from the page and stays open, and a press then is refused; when the car stands it is there
// again. CONTROL: without the switch the door has no such page.
func TestHerRealQuestionIsOnThePageAndAPressAnswersIt(t *testing.T) {
	sm := standIn(t, "PARKED")
	home, rules := startHome(t), []string{shipped(t, true)}
	d, err := os.MkdirTemp("/tmp", "ncq")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	sock := filepath.Join(d, "pages.sock")
	dial := func() (*grpc.ClientConn, context.Context) {
		conn, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		ctx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(context.Background(), "plugin", fmt.Sprint(questionPageID)), 60*time.Second)
		t.Cleanup(cancel)
		return conn, ctx
	}
	runningWith(t, Options{Home: home, Rules: rules, Pages: "unix:" + sock}, func(c *Car) {
		conn, ctx := dial()
		var out np.PageAnswer
		if err := conn.Invoke(ctx, "/"+doorService+"/Call", &np.PageCall{Path: "/api/cards"}, &out); status.Code(err) != codes.NotFound {
			t.Fatalf("CONTROL, without the switch: %v %d %s", err, out.Status, out.Body)
		}
	})
	runningWith(t, Options{Home: home, Rules: rules, Pages: "unix:" + sock, QuestionPage: true}, func(c *Car) {
		conn, ctx := dial()
		call := func(path, body string) (uint32, string) {
			t.Helper()
			var out np.PageAnswer
			if err := conn.Invoke(ctx, "/"+doorService+"/Call", &np.PageCall{Path: path, Body: []byte(body)}, &out); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			return out.Status, string(out.Body)
		}
		cards := func() []core.CardView {
			t.Helper()
			status, body := call("/api/cards", "")
			if status != 200 {
				t.Fatalf("the page's read: %d %s", status, body)
			}
			return cardsOf(t, []byte(body))
		}
		becomes := func(what string, n int) []core.CardView {
			t.Helper()
			var got []core.CardView
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if got = cards(); len(got) == n {
					return got
				}
			}
			t.Fatalf("%s: the page has %d cards, want %d: %+v", what, len(got), n, got)
			return nil
		}
		for end := time.Now().Add(6 * time.Second); c.car.State() != "parked" && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		}
		answers := make(chan string, 4)
		hold := func(id, what string) {
			t.Helper()
			st := c.K.HoldForConfirmation(core.Held{ID: id, Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music",
				What: what, Answer: func(choice string) (string, error) { answers <- id + ":" + choice; return "done", nil }})
			if st != "asked" {
				t.Fatalf("%s held: %s", id, st)
			}
		}
		press := func(v core.CardView, generation, option string) (uint32, string) {
			arg, _ := json.Marshal(map[string]string{"card": v.Card, "generation": generation, "option": option})
			b, _ := json.Marshal(map[string]string{"action": "choice_answer", "arg": string(arg)})
			return call("/api/do", string(b))
		}
		becomes("before she asks", 0)
		hold("q-1", "play the radio")
		q := becomes("she asks, the car parked", 1)[0]
		var ids []string
		for _, o := range q.Options {
			ids = append(ids, o.ID)
		}
		if q.State != "open" || q.Kind != "confirm" || !strings.Contains(q.Question, "play the radio") || strings.Join(ids, " ") != "yes no" || q.Until <= q.Opened {
			t.Fatalf("her question on the page: %+v", q)
		}
		if status, body := press(q, "another", "yes"); status == 200 || len(answers) != 0 || len(cards()) != 1 {
			t.Fatalf("a press for another generation: %d %s, answered %d", status, body, len(answers))
		}
		if status, body := press(q, q.Generation, "yes"); status != 200 {
			t.Fatalf("a press of yes: %d %s", status, body)
		}
		select {
		case got := <-answers:
			if got != "q-1:yes" {
				t.Fatalf("answered: %s", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the press answered nothing")
		}
		becomes("answered", 0)
		if status, _ := press(q, q.Generation, "yes"); status == 200 || len(answers) != 0 {
			t.Errorf("a second press on the answered card: %d, answered %d", status, len(answers))
		}
		// on the road
		hold("q-2", "play the news")
		q2 := becomes("the second question", 1)[0]
		sm.say("DRIVING")
		becomes("the car drives off", 0)
		if len(c.K.Asking()) != 1 {
			t.Errorf("on the road the question is open no more: %v", c.K.Asking())
		}
		if status, _ := press(q2, q2.Generation, "yes"); status == 200 || len(answers) != 0 {
			t.Errorf("a press on a card that is on no screen: %d, answered %d", status, len(answers))
		}
		sm.say("PARKED")
		if back := becomes("the car stands", 1)[0]; back.Card != q2.Card || back.Generation != q2.Generation || back.Question != q2.Question {
			t.Errorf("standing again: %+v, was %+v", back, q2)
		}
		// another action, with her real panel behind: refused by the node
		if status, body := call("/api/do", `{"action":"dnd","arg":"on"}`); status != 404 || !strings.Contains(body, "not in the car yet (dnd)") {
			t.Errorf("another action: %d %s", status, body)
		}
	})
}

// In a car the page is the plugin the ledger names, and hers only when that plugin is installed and says that its
// node is hers (ivx manifests/addresses.yaml: {id: 26, name: nina-question}; the row agreed on s-fd30baf8, 25
// December 2026): by another id, under another name, or served by somebody else, she does not serve it.
func TestInACarTheQuestionsPageIsThePluginTheLedgerNames(t *testing.T) {
	if questionPageID != 26 || questionPageName != "nina-question" {
		t.Fatalf("the page is %q, id %d: the ledger's row says nina-question, 26", questionPageName, questionPageID)
	}
	installed := func(dir, yaml string) string {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "plugin.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	for _, c := range []struct {
		what, dir, yaml string
		want            bool
	}{
		{"the ledger's plugin, served by her", "nina-question", "id: 26\nname: nina-question\nserved_by: nina\n", true},
		{"CONTROL: another id", "nina-question", "id: 16\nname: nina-question\nserved_by: nina\n", false},
		{"CONTROL: not said to be hers", "nina-question", "id: 26\nname: nina-question\n", false},
		{"CONTROL: the name it had before the ledger", "questions", "id: 26\nname: questions\nserved_by: nina\n", false},
		{"CONTROL: nothing installed", "settings", "id: 16\nname: settings\nserved_by: nina\n", false},
	} {
		if got := port.Serves([]string{installed(c.dir, c.yaml)}, questionPageName, questionPageID); got != c.want {
			t.Errorf("%s: served %v, want %v", c.what, got, c.want)
		}
	}
}
