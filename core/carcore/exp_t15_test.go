package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"

	"github.com/nina-ai-dev/nina-core/core"
)

// EXP-T15, THE VOICE'S SIDE (IVX-EXP, Experience Orchestration v0.2, the table of tests):
//
//	"EXP-T15 | Choice selected via voice, touch or rotary | Same semantic `choiceId`; one action admission"
//
// In her core the choice's identity is three words: the card, its generation, and the option's id. The view she
// tells her screens carries them, a touch sends them back (her panel's action choice_answer: the dial's press is
// that same action, ivx-hmi's side), and a spoken answer settles the SAME card of the SAME generation with the SAME
// option's id: the view that closes it says which option and how (said, tapped). Over her real panel, the car
// parked, with the car's real rules:
//
//  1. answered by voice: the held deed is answered once; the card closes with the id of the option a touch would
//     send, 'said'; a touch on it afterwards is refused, and a second spoken yes answers nothing.
//  2. answered by touch: the same id, 'tapped'; a spoken yes afterwards answers nothing.
//  3. BOTH AT THE SAME MOMENT, the same option, ten times: the deed is answered ONCE each time.
//  4. both at the same moment, yes by touch and no by voice, ten times: ONE answer, and the card closes with the
//     option the deed was answered with.
//
// NOT HERE: the dial (rotary) and the shell: ivx-hmi's tests; a card of several options asked by her model's own
// call (choose): nina-core's (TestACardIsOneViewWhoseCloseSaysWhy).
func TestEXP_T15AChoiceByVoiceOrTouchIsOneChoiceAdmittedOnce(t *testing.T) {
	standIn(t, "PARKED")
	home := carHome(t, "http://127.0.0.1:9/v1", "")
	car, c := startedWith(t, home, socket(t), []string{shipped(t, true)})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	evs, err := c.Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cards := make(chan *panelv1.AskedCard, 256)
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
			return a
		case <-time.After(8 * time.Second):
			t.Fatalf("%s: no card in 8 s", what)
		}
		return nil
	}
	deadline := time.Now().Add(6 * time.Second) // her first look at the car, and a view on her stream
	for car.car.State() != "parked" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(1200 * time.Millisecond)

	var mu sync.Mutex
	answers := map[string][]string{} // each held deed's answers, as they came
	hold := func(id string) *panelv1.AskedCard {
		t.Helper()
		st := car.K.HoldForConfirmation(core.Held{ID: id, Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music",
			What: "play the radio (" + id + ")", Answer: func(choice string) (string, error) {
				mu.Lock()
				answers[id] = append(answers[id], choice)
				mu.Unlock()
				return "done", nil
			}})
		if st != "asked" {
			t.Fatalf("%s held: %s", id, st)
		}
		a := next(id + ": the question")
		if a.GetState() != "open" {
			t.Fatalf("%s: the card: %v", id, a)
		}
		return a
	}
	answered := func(id string) []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), answers[id]...)
	}
	settled := func(id string) []string { // its answers, once one has come and no other follows it
		t.Helper()
		for end := time.Now().Add(8 * time.Second); len(answered(id)) == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: nothing answered the held deed", id)
			}
		}
		time.Sleep(400 * time.Millisecond)
		return answered(id)
	}
	press := func(a *panelv1.AskedCard, option string) error {
		arg, _ := json.Marshal(map[string]string{"card": a.GetCard(), "generation": a.GetGeneration(), "option": option})
		_, err := c.Do(ctx, &panelv1.Action{Action: "choice_answer", Arg: string(arg)})
		return err
	}
	optionOf := func(a *panelv1.AskedCard, label string) string { // the id a touch on that label sends
		t.Helper()
		for _, o := range a.GetOptions() {
			if o.GetLabel() == label {
				return o.GetId()
			}
		}
		t.Fatalf("no option %q on the card: %v", label, a.GetOptions())
		return ""
	}
	closed := func(id string, a *panelv1.AskedCard) *panelv1.AskedCard {
		t.Helper()
		b := next(id + ": answered")
		if b.GetState() != "answered" || b.GetCard() != a.GetCard() || b.GetGeneration() != a.GetGeneration() {
			t.Fatalf("%s: the card that closes is the card that asked: %v, asked %v", id, b, a)
		}
		return b
	}

	// 1: by voice
	a := hold("v-1")
	yes := optionOf(a, "Yes, this once")
	if !car.K.ConfirmFrom(core.ViaRoom, "yes") {
		t.Fatal("a spoken yes was not taken as the answer")
	}
	if got := settled("v-1"); fmt.Sprint(got) != "[yes]" {
		t.Errorf("by voice: the held deed was answered %v", got)
	}
	if b := closed("v-1", a); b.GetChosen() != yes || b.GetBy() != "said" {
		t.Errorf("by voice: the card closed with %q %q, want the touch's own id %q, said", b.GetChosen(), b.GetBy(), yes)
	}
	if err := press(a, yes); err == nil {
		t.Error("by voice, then a touch on the same card: taken")
	}
	if car.K.ConfirmFrom(core.ViaRoom, "yes") {
		t.Error("by voice, then a second spoken yes: taken")
	}
	// 2: by touch
	a = hold("t-1")
	if err := press(a, yes); err != nil {
		t.Fatalf("the touch: %v", err)
	}
	if b := closed("t-1", a); b.GetChosen() != yes || b.GetBy() != "tapped" {
		t.Errorf("by touch: the card closed with %q %q", b.GetChosen(), b.GetBy())
	}
	if car.K.ConfirmFrom(core.ViaRoom, "yes") {
		t.Error("by touch, then a spoken yes: taken")
	}
	for _, id := range []string{"v-1", "t-1"} {
		if got := settled(id); len(got) != 1 {
			t.Errorf("%s: answered %d times: %v", id, len(got), got)
		}
	}
	// 3 and 4: both at the same moment
	for _, spoken := range []string{"yes", "no"} {
		for i := 0; i < 10; i++ {
			id := fmt.Sprintf("both-%s-%d", spoken, i)
			a := hold(id)
			var wg sync.WaitGroup
			start := make(chan struct{})
			wg.Add(2)
			go func() { defer wg.Done(); <-start; car.K.ConfirmFrom(core.ViaRoom, spoken) }()
			go func() { defer wg.Done(); <-start; press(a, yes) }()
			close(start)
			wg.Wait()
			got := settled(id)
			if len(got) != 1 {
				t.Errorf("%s: voice (%s) and touch (yes) at one moment: the deed was answered %d times: %v", id, spoken, len(got), got)
				for len(cards) > 0 { // what the screens were told of it, before the next
					<-cards
				}
				continue
			}
			if b := closed(id, a); b.GetChosen() != got[0] {
				t.Errorf("%s: the card closed with %q, the deed was answered %q", id, b.GetChosen(), got[0])
			}
			select {
			case x := <-cards:
				t.Errorf("%s: its card was told once more: %v", id, x)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
}
