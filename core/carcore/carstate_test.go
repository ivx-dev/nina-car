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

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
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
	// her rules were asked again at each move of the value and at no other telling, with the source named; and once
	// more where they were busy when the question was put (her director routes for her first beats): that telling
	// is owed and its answer nobody's, so they are asked again when they are free (nina-core, carLater)
	const moves = "sm:parked sm:driving sm:started sm:state_unknown sm:parked sm:state_unknown sm:parked"
	if got := strings.Join(asked, " "); got != moves && got != "sm:parked "+moves {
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

// seated: a stand-in for the Vehicle Observer's answer, for her tests alone (askSeats).
type seated struct {
	mu  sync.Mutex
	say *vo.CabinSeats // nil: nobody answers
}

func (s *seated) set(a *vo.CabinSeats) {
	s.mu.Lock()
	s.say = a
	s.mu.Unlock()
}

func (s *seated) ask(context.Context) (*vo.CabinSeats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.say == nil {
		return nil, errors.New("no route to host")
	}
	return s.say, nil
}

// HER CAR CORE ASKS THE OBSERVER WHO SITS WHERE AND KEEPS THE STAYS, and her log has of it whether the observer
// answers, its source's name and the number of seats, once for each change; NO ROW OF HER LOG HAS A SEAT'S NAME OR
// ITS READING. When the observer falls silent for longer than an answer is valid, every stay has ended.
func TestSheKeepsTheStaysAndHerLogHasNothingOfASeat(t *testing.T) {
	standIn(t, "PARKED")
	obs := &seated{say: &vo.CabinSeats{Source: vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN, Seat: []*vo.CabinSeat{
		{Position: "driver_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, Stay: 5},
		{Position: "front_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY},
		{Position: "rear_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_NOT_KNOWN}}}}
	was := askSeats
	askSeats = func() func(context.Context) (*vo.CabinSeats, error) { return obs.ask }
	t.Cleanup(func() { askSeats = was })
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		fold := c.seats.Fold
		seats, source, answers := fold.Read()
		if len(seats) != 3 || !answers || source != "stand_in" || seats[0] != (cabin.Seat{Position: "driver_seat", Occupancy: cabin.Taken, Episode: seats[0].Episode}) ||
			seats[0].Episode == 0 || seats[1] != (cabin.Seat{Position: "front_seat", Occupancy: cabin.Empty}) || seats[2] != (cabin.Seat{Position: "rear_seat", Occupancy: cabin.NotKnown}) {
			t.Errorf("the fold after two seconds of her running: %v %q %v", seats, source, answers)
		}
		first := seats[0].Episode
		obs.set(nil)
		time.Sleep(cabin.Valid + cabin.Every + 300*time.Millisecond)
		seats, _, answers = fold.Read()
		if answers || len(seats) != 3 || seats[0].Occupancy != cabin.NotKnown || seats[0].Episode != 0 {
			t.Errorf("the observer silent: %v, answers %v", seats, answers)
		}
		obs.set(&vo.CabinSeats{Source: vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN, Seat: []*vo.CabinSeat{
			{Position: "driver_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, Stay: 5}}})
		time.Sleep(cabin.Every + 300*time.Millisecond)
		seats, _, answers = fold.Read()
		if !answers || seats[0].Occupancy != cabin.Taken || seats[0].Episode == 0 || seats[0].Episode == first {
			t.Errorf("the observer back with its same number: %v (the stay before was %d)", seats, first)
		}
	})
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var rows []string
	n := 0
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		n++
		for _, word := range []string{"driver_seat", "front_seat", "rear_seat", "not_known", "episode", "occupancy"} {
			if strings.Contains(string(e.Data), word) || strings.Contains(e.Key, word) || strings.Contains(e.Cause, word) {
				t.Errorf("her log's row %s %s has %q: %s", e.Stream, e.Kind, word, e.Data)
			}
		}
		if e.Kind == "cabin_seats" {
			rows = append(rows, string(e.Data))
		}
		return nil
	})
	want := []string{`{"answers":true,"seats":3,"source":"stand_in"}`, `{"answers":false,"seats":0,"source":""}`, `{"answers":true,"seats":3,"source":"stand_in"}`}
	if n < 5 || strings.Join(rows, " ") != strings.Join(want, " ") {
		t.Errorf("her log of the seats (%d rows read):\n%s\nwant\n%s", n, strings.Join(rows, " "), strings.Join(want, " "))
	}
}
