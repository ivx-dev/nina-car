package carcore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"

	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
)

func seatsSay(taken bool) *vo.CabinSeats {
	driver := &vo.CabinSeat{Position: "driver_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY}
	if taken {
		driver = &vo.CabinSeat{Position: "driver_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, Stay: 7}
	}
	return &vo.CabinSeats{Source: vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN, Seat: []*vo.CabinSeat{driver,
		{Position: "front_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY},
		{Position: "rear_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY}}}
}

// IN A CAR SHE GREETS WHOEVER GETS IN AFTER THE CABIN WAS EMPTY, BY HER MOOD (ivx-controller's orders: "her moods run
// in the car: her look, temperament, greeting"; "behind -temperament, off as a car ships, as her moods are"). Her log
// says she last lived an hour ago; the cabin reads empty when she starts; the person turns her greeting on; the driver
// sits down: her rules are asked and she is given the greeting to say (her log's presence/greeting {said: true}, and
// no length of the emptiness, which is the seats').
// CONTROLS: her greeting never turned on; a temperament in which no mood of hers greets; no temperament at all (a car
// as it ships), the switch forced past her panel; she last lived a moment ago (started anew while driving).
func TestInACarSheGreetsWhoeverGetsInAfterTheCabinWasEmptyByHerMood(t *testing.T) {
	greets := madeUpTemperament + "greet_after: 10m\nengage: {greet: 0.1}\n"
	for _, c := range []struct {
		name        string
		temperament string // "": none given
		on          bool
		lastLived   time.Duration
		want        bool
	}{
		{"on, a mood that greets, an hour since she last lived", greets, true, time.Hour, true},
		{"CONTROL: never turned on", greets, false, time.Hour, false},
		{"CONTROL: no mood of hers greets", madeUpTemperament + "greet_after: 10m\nengage: {greet: 0.99}\n", true, time.Hour, false},
		{"CONTROL: a car as it ships, no temperament", "", true, time.Hour, false},
		{"CONTROL: she last lived a moment ago", greets, true, 5 * time.Second, false},
	} {
		standIn(t, "PARKED")
		obs := &seated{say: seatsSay(false)}
		was := askSeats
		askSeats = func() func(context.Context) (*vo.CabinSeats, error) { return obs.ask }
		home := startHome(t)
		if err := os.MkdirAll(filepath.Dir(LogPath(home)), 0o700); err != nil {
			t.Fatal(err)
		}
		L, err := nlog.Open(LogPath(home)) // her last life: a row of that time
		if err != nil {
			t.Fatal(err)
		}
		L.Append(now()-c.lastLived.Seconds(), "sys", "start", "", "", map[string]any{}, 1)
		L.Close()
		o := Options{Home: home, Rules: []string{shipped(t, true)}}
		if c.temperament != "" {
			o.Temperament = temperamentFile(t, c.temperament)
		}
		runningWith(t, o, func(car *Car) {
			if c.on {
				if ok, err := car.K.Action("greet", "on"); !ok || err != nil {
					t.Fatalf("%s: greet on: %v %v", c.name, ok, err)
				}
			}
			obs.set(seatsSay(true)) // the driver sits down
			said := false
			for end := time.Now().Add(4 * time.Second); time.Now().Before(end) && !said; time.Sleep(100 * time.Millisecond) {
				for _, r := range rows(t, home, "presence", "greeting") {
					said = said || strings.Contains(r, `"said":true`)
				}
			}
			if said != c.want {
				t.Errorf("%s: she was given the greeting to say: %v, want %v (her log's rows of it: %v)", c.name, said, c.want, rows(t, home, "presence", "greeting"))
			}
			for _, r := range rows(t, home, "presence", "greeting") {
				if strings.Contains(r, "empty_for") {
					t.Errorf("%s: her log says for how long the cabin was empty: %s", c.name, r)
				}
			}
		})
		askSeats = was
	}
}
