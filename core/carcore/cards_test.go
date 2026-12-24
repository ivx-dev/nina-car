package carcore

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nina-ai-dev/nina-core/core"
)

// HER QUESTION IS A CARD ON HER PANEL IN THE CAR, over her real gRPC panel with the car's real rules: asked while the
// car is parked, a view gets the card typed (the question, yes and no and no standing yes, when it lapses); a press of yes answers
// it as a voice's yes does (the held deed's answer is called, the card comes back answered, by a tap); a press for a
// card that is closed is refused with its words. A question open when the car drives off is withdrawn from her
// screens and stays open; when the car stands it opens again as the same card. A view that opens later gets the
// cards with her conversation. NOT HERE: the lapse by time (two minutes: nina-core's test).
func TestHerQuestionIsACardOnHerPanel(t *testing.T) {
	sm := standIn(t, "PARKED")
	home := carHome(t, "http://127.0.0.1:9/v1", "")
	car, c := startedWith(t, home, socket(t), []string{shipped(t, true)})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	evs, err := c.Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cards := make(chan *panelv1.AskedCard, 32)
	go func() {
		for {
			e, err := evs.Recv()
			if err != nil {
				close(cards)
				return
			}
			if a := e.GetCard(); a != nil {
				cards <- a
			}
		}
	}()
	next := func(what string) *panelv1.AskedCard {
		t.Helper()
		select {
		case a, ok := <-cards:
			if !ok {
				t.Fatalf("%s: her stream ended", what)
			}
			record(t, a)
			return a
		case <-time.After(8 * time.Second):
			t.Fatalf("%s: no card in 8 s", what)
		}
		return nil
	}
	none := func(what string) {
		t.Helper()
		select {
		case a := <-cards:
			t.Fatalf("%s: a card nobody expects: %v", what, a)
		case <-time.After(1500 * time.Millisecond):
		}
	}
	deadline := time.Now().Add(6 * time.Second) // her first look at the car, and a view on her stream
	for car.car.State() != "parked" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(1200 * time.Millisecond)
	answers := make(chan string, 4)
	hold := func(id, what string) {
		t.Helper()
		st := car.K.HoldForConfirmation(core.Held{ID: id, Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music",
			What: what, Answer: func(choice string) (string, error) { answers <- id + ":" + choice; return "done", nil }})
		if st != "asked" {
			t.Fatalf("%s held: %s", id, st)
		}
	}
	press := func(a *panelv1.AskedCard, option string) error {
		arg, _ := json.Marshal(map[string]string{"card": a.GetCard(), "generation": a.GetGeneration(), "option": option})
		_, err := c.Do(ctx, &panelv1.Action{Action: "choice_answer", Arg: string(arg)})
		return err
	}

	// 1: she asks, the car parked
	hold("q-1", "play the radio")
	a := next("the question")
	if a.GetState() != "open" || a.GetKind() != "confirm" || a.GetCard() == "" || a.GetGeneration() == "" || !strings.Contains(a.GetQuestion(), "play the radio") ||
		a.GetUntil() <= a.GetOpened() || a.GetOpened() == 0 {
		t.Fatalf("the card opened: %v", a)
	}
	var ids, labels []string
	for _, o := range a.GetOptions() {
		ids, labels = append(ids, o.GetId()), append(labels, o.GetLabel())
	}
	// In the car a question is answered yes or no: the standing yes ("Always for this") is not offered (ivx-controller
	// on revisor's advice, s-6cc9d47a: every screen and every turn is the owner's today, so whoever reaches the glass
	// would give a lasting permission in the owner's name; it comes in when the owner rules whose role a touch carries).
	if strings.Join(ids, " ") != "yes no" || strings.Join(labels, " | ") != "Yes, this once | No" {
		t.Errorf("its options: %v %v", ids, labels)
	}
	// a press for another generation is refused with its words, and the card stays
	wrong := &panelv1.AskedCard{Card: a.GetCard(), Generation: "another"}
	if err := press(wrong, "yes"); status.Code(err) != codes.InvalidArgument || err == nil {
		t.Errorf("a press for another generation: %v", err)
	}
	if err := press(a, "perhaps"); status.Code(err) != codes.InvalidArgument {
		t.Errorf("a press of no option of the card: %v", err)
	}
	// the standing yes is no option here, tapped or said: a press of it is refused, and the word alone answers nothing
	if err := press(a, "always"); status.Code(err) != codes.InvalidArgument {
		t.Errorf("a press of always: %v", err)
	}
	if car.K.ConfirmFrom(core.ViaRoom, "always") {
		t.Error("'always' said in the car was taken as an answer")
	}
	if len(car.K.Asking()) != 1 || len(answers) != 0 {
		t.Fatalf("after three presses and a word not taken: open %v, answered %d", car.K.Asking(), len(answers))
	}
	// 2: a press of yes
	if err := press(a, "yes"); err != nil {
		t.Fatalf("the press: %v", err)
	}
	select {
	case got := <-answers:
		if got != "q-1:yes" {
			t.Errorf("the held deed was answered %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the press released nothing")
	}
	if b := next("answered"); b.GetState() != "answered" || b.GetChosen() != "yes" || b.GetBy() != "tapped" || b.GetCard() != a.GetCard() || b.GetGeneration() != a.GetGeneration() {
		t.Errorf("the card answered: %v", b)
	}
	if err := press(a, "yes"); status.Code(err) != codes.InvalidArgument {
		t.Errorf("a press on the card answered: %v", err)
	}
	// 4 and 5: a question open when the car drives off, and when it stands again
	hold("q-2", "play the news")
	q := next("the second question")
	if q.GetState() != "open" || q.GetGeneration() == a.GetGeneration() {
		t.Fatalf("the second question: %v", q)
	}
	sm.say("DRIVING")
	if w := next("the car drives off"); w.GetState() != "withdrawn" || w.GetCard() != q.GetCard() || w.GetGeneration() != q.GetGeneration() {
		t.Errorf("driving off: %v", w)
	}
	if len(car.K.Asking()) != 1 {
		t.Errorf("on the road the question is open no more: %v", car.K.Asking())
	}
	if err := press(q, "yes"); status.Code(err) != codes.InvalidArgument || len(answers) != 0 {
		t.Errorf("a press on a card that is on no screen: %v, answered %d", err, len(answers))
	}
	sm.say("READY")
	back := next("the car stands")
	if back.GetState() != "open" || back.GetCard() != q.GetCard() || back.GetGeneration() != q.GetGeneration() || back.GetQuestion() != q.GetQuestion() {
		t.Errorf("standing again: %v, was %v", back, q)
	}
	// a question asked on the road is no card at all
	sm.say("DRIVING")
	next("driving off again")
	if err := press(back, "no"); err == nil {
		t.Error("a press taken on the road")
	}
	car.K.ConfirmFrom(core.ViaRoom, "no") // answered in words, on the road
	select {
	case got := <-answers:
		if got != "q-2:no" {
			t.Errorf("answered in words: %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a no in words on the road settled nothing")
	}
	hold("q-3", "play some jazz")
	none("asked on the road")
	sm.say("PARKED")
	if p := next("parked with the question still open"); p.GetState() != "open" || !strings.Contains(p.GetQuestion(), "play some jazz") {
		t.Errorf("the question asked on the road, the car parked: %v", p)
	}
	// a view that opens later: the cards with her conversation
	conv, err := c.GetConversation(ctx)
	var states []string
	for _, e := range conv.GetEvents() {
		if x := e.GetCard(); x != nil {
			states = append(states, x.GetState())
		}
	}
	if err != nil || strings.Join(states, " ") != "open answered open withdrawn open withdrawn open" {
		t.Errorf("her conversation's cards: %v (%v)", states, err)
	}
}

// record: with QUESTION_CARD_RECORD set to a file, each card of the test above is appended to it as her panel's JSON
// (the view's fixture: s-6cc9d47a).
func record(t *testing.T, a *panelv1.AskedCard) {
	path := os.Getenv("QUESTION_CARD_RECORD")
	if path == "" {
		return
	}
	b, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.Write(append(b, '\n'))
}

// EVERY KEY OF HER CARD'S VIEW IS IN HER PANEL'S CONTRACT: core.CardView with every field set is read into the
// contract's AskedCard with unknown keys refused, and comes back the same. A key her core gains that the contract
// lacks fails here, not silently on a screen.
func TestEveryKeyOfHerCardIsInThePanelsContract(t *testing.T) {
	v := core.CardView{Card: "c", Generation: "g", Kind: "confirm", Question: "q", None: "n", To: []string{"owner"}, Opened: 1.5, Until: 2.5,
		State: "answered", Chosen: "yes", By: "tapped", Multiple: true, Done: "Done", ChosenSet: []string{"yes"},
		Options: []core.CardOption{{ID: "yes", Label: "Yes", Detail: "d", Ticked: true}}}
	for _, x := range []any{v, v.Options[0]} { // no field left at its zero value: an omitted key would test nothing
		r := reflect.ValueOf(x)
		for i := 0; i < r.NumField(); i++ {
			if r.Field(i).IsZero() {
				t.Fatalf("%s.%s is not set in this test", r.Type().Name(), r.Type().Field(i).Name)
			}
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	a := &panelv1.AskedCard{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(b, a); err != nil {
		t.Fatalf("her card's JSON has a key the contract lacks: %v\n%s", err, b)
	}
	back, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	json.Unmarshal(b, &want)
	json.Unmarshal(back, &got)
	if !reflect.DeepEqual(want, got) {
		t.Errorf("read into the contract and written again:\n%s\nher core's:\n%s", back, b)
	}
}
