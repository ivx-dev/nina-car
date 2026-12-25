package carcore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-core/core"

	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
)

// THE ONE TAKEN SEAT (ivx-controller's orders, "HeardFrom's seat"; its ruling of 25 December 2026: "'exactly one seat
// taken: whoever speaks sits there' ... with its controls (two seats taken: as today; none known: as today)"). A look
// names a seat only when the observer answers, every seat is known and one is taken by a stay that stands.
func TestTheLoneSeatIsTheOneTakenWhereEverySeatIsKnown(t *testing.T) {
	noStay := look(true, cabin.Empty, cabin.Empty, cabin.Taken)
	noStay.Seats[2].Episode = 0
	staleRear := look(false, cabin.Empty, cabin.Empty, cabin.Taken)
	for name, c := range map[string]struct {
		l    cabin.Look
		want string
	}{
		"the driver alone":                                  {driverIn, "driver_seat"},
		"the front passenger alone":                         {look(true, cabin.Empty, cabin.Taken, cabin.Empty), "front_seat"},
		"somebody alone in the rear":                        {rearIn, "rear_seat"},
		"CONTROL: two seats taken":                          {look(true, cabin.Taken, cabin.Empty, cabin.Taken), ""},
		"CONTROL: all three taken":                          {look(true, cabin.Taken, cabin.Taken, cabin.Taken), ""},
		"CONTROL: nobody":                                   {allEmpty, ""},
		"CONTROL: one taken, another not known":             {look(true, cabin.NotKnown, cabin.Empty, cabin.Taken), ""},
		"CONTROL: one taken, the last one not known":        {look(true, cabin.Taken, cabin.Empty, cabin.NotKnown), ""},
		"CONTROL: none known":                               {look(true, cabin.NotKnown, cabin.NotKnown, cabin.NotKnown), ""},
		"CONTROL: the observer does not answer":             {silent, ""},
		"CONTROL: a seat taken, of an observer gone silent": {staleRear, ""},
		"CONTROL: taken by no stay that stands":             {noStay, ""},
		"CONTROL: a car's map without seats":                {noSeats, ""},
	} {
		if got := loneSeat(c.l); got != c.want {
			t.Errorf("%s: heard from %q, want %q", name, got, c.want)
		}
	}
}

// THE OWNER'S ROLES BY SEAT (the owner: "(owner, member, guest) == driver, right seat, rear/undetermined"; "every
// touch is authorized"): the table her core is given with the option, and the one without it, where a turn is from no
// seat and that is the owner's.
func TestTheCarsSeatsHaveTheOwnersRolesBySeat(t *testing.T) {
	s := SeatedSeats()
	for position, want := range map[string]string{"driver_seat": core.Owner, "front_seat": core.Member, "rear_seat": core.Guest,
		"": core.Owner, "a seat the map got later": core.Guest} {
		if got := s.RoleAt(position); got != want {
			t.Errorf("at %q: %s, want %s", position, got, want)
		}
	}
	if got := s.RoleAt(s.Screen); got != core.Owner {
		t.Errorf("a touch on her screens is %s's, want the owner's", got)
	}
	if got := seatsOf(true).RoleAt("front_seat"); got != core.Member {
		t.Errorf("with the option her core's table gives the front seat %s", got)
	}
	if got := seatsOf(false); len(got.Roles) != 1 || got.RoleAt("") != core.Owner {
		t.Errorf("CONTROL: without the option her core's table is %+v, want the unsensed one", got.Roles)
	}
}

func cabinSays(driver, front, rear vo.SeatOccupancy) *vo.CabinSeats {
	a := &vo.CabinSeats{Source: vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN}
	for i, o := range []vo.SeatOccupancy{driver, front, rear} {
		s := &vo.CabinSeat{Position: []string{"driver_seat", "front_seat", "rear_seat"}[i], Occupancy: o}
		if o == seatTaken {
			s.Stay = uint64(11 + i)
		}
		a.Seat = append(a.Seat, s)
	}
	return a
}

const (
	seatTaken = vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN
	seatEmpty = vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY
)

// IN A CAR, WITH THE OPTION, WHOEVER SPEAKS ALONE IN THE CABIN HAS THEIR SEAT'S ROLE (ivx-controller's ruling of
// 25 December 2026: "BUILD IT BEHIND AN OPTION THAT IS OFF, on main, with its controls (two seats taken: as today;
// none known: as today) ... only who the turn is heard from"). Her real core on stand-in seats: who asks, as her core
// reads it for a deed (Core.AsksAs), follows the cabin from one look to the next, and falls back to the owner when
// the cabin is certain no longer. CONTROL: a car as it ships (no option): the same cabin, and everybody is the owner.
func TestInACarWhoeverSpeaksAloneHasTheirSeatsRoleWithTheOption(t *testing.T) {
	unknown := vo.SeatOccupancy(0)
	steps := []struct {
		name string
		say  *vo.CabinSeats // nil: the observer answers nobody
		with string         // who asks, with the option
	}{
		{"somebody alone in the rear", cabinSays(seatEmpty, seatEmpty, seatTaken), core.Guest},
		{"the front passenger gets in too (two taken: as today)", cabinSays(seatEmpty, seatTaken, seatTaken), core.Owner},
		{"the driver alone", cabinSays(seatTaken, seatEmpty, seatEmpty), core.Owner},
		{"the front passenger alone", cabinSays(seatEmpty, seatTaken, seatEmpty), core.Member},
		{"the front passenger, the rear seat not known", cabinSays(seatEmpty, seatTaken, unknown), core.Owner},
		{"somebody alone in the rear again", cabinSays(seatEmpty, seatEmpty, seatTaken), core.Guest},
		{"the observer answers nobody", nil, core.Owner},
		{"none known", cabinSays(unknown, unknown, unknown), core.Owner},
	}
	for _, option := range []bool{true, false} {
		standIn(t, "PARKED")
		obs := &seated{say: cabinSays(seatEmpty, seatEmpty, seatEmpty)}
		was := askSeats
		askSeats = func() func(context.Context) (*vo.CabinSeats, error) { return obs.ask }
		home := startHome(t)
		runningWith(t, Options{Home: home, Rules: []string{shipped(t, true)}, LoneSeat: option}, func(car *Car) {
			if got := car.K.AsksAs(); got != core.Owner {
				t.Errorf("option %v, an empty cabin: who asks is %s, want the owner", option, got)
			}
			if seated := len(car.K.Cfg.Seats.Roles) > 1; seated != option { // a car as it ships has the unsensed table
				t.Errorf("option %v: her core's table of seats is %v", option, car.K.Cfg.Seats.Roles)
			}
			for _, s := range steps {
				want := core.Owner
				if option {
					want = s.with
				}
				obs.set(s.say)
				got := ""
				// a look comes about once a second; an answer of the observer stands for cabin.Valid after it is gone.
				// Without the option nothing is to come: two looks' time, and it must still be the owner.
				wait := cabin.Valid + 3*time.Second
				if !option {
					wait = 2 * cabin.Every
				}
				for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
					if got = car.K.AsksAs(); got == want && option {
						break
					}
				}
				if got != want {
					t.Errorf("option %v, %s: who asks is %s, want %s", option, s.name, got, want)
				}
			}
			on := false
			for _, r := range rows(t, home, "sys", "heard_from") {
				on = on || strings.Contains(r, `"lone_seat":true`)
				if strings.Contains(r, "seat\":\"") || strings.Contains(r, "rear") || strings.Contains(r, "guest") {
					t.Errorf("her log's row of the option says something of a seat: %s", r)
				}
			}
			if on != option {
				t.Errorf("option %v: her log says the option is on: %v (rows %v)", option, on, rows(t, home, "sys", "heard_from"))
			}
		})
		askSeats = was
	}
}
