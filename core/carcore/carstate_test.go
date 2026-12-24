package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// source: a stand-in for State Management's answer, for her tests alone (askCar).
type source struct {
	mu   sync.Mutex
	word string // "": nobody answers
}

func (s *source) say(word string) {
	s.mu.Lock()
	s.word = word
	s.mu.Unlock()
}

func (s *source) ask(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.word == "" {
		return "", errors.New("no route to host")
	}
	return s.word, nil
}

func standIn(t *testing.T, word string) *source {
	s := &source{word: word}
	was := askCar
	askCar = func() func(context.Context) (string, error) { return s.ask }
	t.Cleanup(func() { askCar = was })
	return s
}

// HER CAR CORE READS THE CAR'S STATE FROM ITS SOURCE, AND A QUESTION OF HERS FOLLOWS IT, with the car's real rules:
// while the car stands (parked, or started) an open question is a card on her screens; on the road, and whenever the
// state is not known (the machine's own word, or nobody answering for longer than a word is valid), it is not, and it
// comes back when the car stands again. It stays open all the while. Parked with nothing changing for longer than a
// word is valid, it is still a card. Her log has every state taken with its source and the source's own word.
func TestAQuestionIsACardWhileTheCarStands(t *testing.T) {
	sm := standIn(t, "PARKED")
	home := startHome(t)
	running(t, home, []string{shipped(t, true)}, func(k *core.Core) {
		st := k.HoldForConfirmation(core.Held{ID: "q-1", Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music",
			What: "play the radio", Answer: func(string) (string, error) { return "done", nil }})
		if st != "asked" {
			t.Fatalf("the question held: %s", st)
		}
		becomes := func(what string, want int) {
			t.Helper()
			deadline := time.Now().Add(4 * time.Second)
			for len(k.ConfirmCards()) != want && time.Now().Before(deadline) {
				time.Sleep(50 * time.Millisecond)
			}
			if got := len(k.ConfirmCards()); got != want || len(k.Asking()) != 1 {
				t.Fatalf("%s: %d cards, want %d; open %v", what, got, want, k.Asking())
			}
		}
		becomes("parked at her start", 1)
		time.Sleep(3 * time.Second) // longer than a word is valid, and nothing changes
		becomes("parked, three seconds on", 1)
		sm.say("DRIVING")
		becomes("the car drives", 0)
		sm.say("READY")
		becomes("it stands, started", 1)
		sm.say("RUNNING")
		becomes("the machine runs, the car not known", 0)
		sm.say("DEGRADED") // another word that says nothing of the car: her log has it, her rules are not asked again
		time.Sleep(1200 * time.Millisecond)
		becomes("a component is missing", 0)
		sm.say("PARKED")
		becomes("parked again", 1)
		sm.say("")
		becomes("nobody answers any more", 0)
		sm.say("PARKED")
		becomes("the source is back", 1)
	})
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var taken, asked []string
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		var d map[string]any
		if json.Unmarshal(e.Data, &d) != nil {
			return nil
		}
		switch {
		case e.Stream == "sys" && e.Kind == "car_state":
			taken = append(taken, strings.TrimSuffix(d["source"].(string)+":"+d["word"].(string)+"="+d["state"].(string)+" "+d["why"].(string), " "))
		case e.Stream == "confirm" && e.Kind == "car":
			asked = append(asked, d["source"].(string)+":"+d["car"].(string))
		case e.Stream == "sys" && e.Kind == "rules_director":
			if d["car_source"] != "sm" || d["car_state"] != nil {
				t.Errorf("her start's row of the car's state: %v", d)
			}
		}
		return nil
	})
	want := []string{"sm:PARKED=parked", "sm:DRIVING=driving", "sm:READY=started",
		"sm:RUNNING=state_unknown its word says nothing of how the car stands",
		"sm:DEGRADED=state_unknown its word says nothing of how the car stands", "sm:PARKED=parked",
		"sm:=state_unknown nobody answers", "sm:PARKED=parked"}
	if strings.Join(taken, " | ") != strings.Join(want, " | ") {
		t.Errorf("her log of the car's state:\n%s\nwant\n%s", strings.Join(taken, " | "), strings.Join(want, " | "))
	}
	// her rules were asked again at each move of the value and at no other telling, with the source named
	if got := strings.Join(asked, " "); got != "sm:parked sm:driving sm:started sm:state_unknown sm:parked sm:state_unknown sm:parked" {
		t.Errorf("her rules asked how a question is put: %s", got)
	}
}

// With nobody at State Management's address (as on a desk), she starts, reads unknown, and says so once in her log.
func TestWithNoStateManagementTheCarsStateIsUnknown(t *testing.T) {
	standIn(t, "")
	home := startHome(t)
	running(t, home, []string{shipped(t, true)}, func(k *core.Core) {
		st := k.HoldForConfirmation(core.Held{ID: "q-1", Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music",
			What: "play the radio", Answer: func(string) (string, error) { return "done", nil }})
		if st != "asked" || len(k.Asking()) != 1 || len(k.ConfirmCards()) != 0 {
			t.Errorf("the question: %s, open %v, %d cards; want asked, open, no card", st, k.Asking(), len(k.ConfirmCards()))
		}
	})
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var rows []string
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "car_state" {
			rows = append(rows, string(e.Data))
		}
		return nil
	}, "sys")
	if len(rows) != 1 || !strings.Contains(rows[0], `"state":"state_unknown"`) || !strings.Contains(rows[0], `"why":"nobody answers"`) || !strings.Contains(rows[0], `"source":"sm"`) {
		t.Errorf("her log: %v", rows)
	}
}
