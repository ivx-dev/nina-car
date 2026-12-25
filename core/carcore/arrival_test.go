package carcore

import (
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
)

// Looks at a cabin of three seats, for the arrivals' tests.
func look(answers bool, seats ...string) cabin.Look {
	l := cabin.Look{Answers: answers, Source: "stand_in"}
	for i, o := range seats {
		s := cabin.Seat{Position: []string{"driver_seat", "front_seat", "rear_seat"}[i], Occupancy: o}
		if o == cabin.Taken {
			s.Episode = uint64(i + 1)
		}
		l.Seats = append(l.Seats, s)
	}
	return l
}

var (
	driverIn  = look(true, cabin.Taken, cabin.Empty, cabin.Empty)
	rearIn    = look(true, cabin.Empty, cabin.Empty, cabin.Taken)
	allEmpty  = look(true, cabin.Empty, cabin.Empty, cabin.Empty)
	rearBlind = look(true, cabin.Empty, cabin.Empty, cabin.NotKnown)
	silent    = look(false, cabin.NotKnown, cabin.NotKnown, cabin.NotKnown)
	staleSays = look(false, cabin.Empty, cabin.Empty, cabin.Empty) // seats that read empty, of an observer that no longer answers
	noSeats   = look(true)
)

// THE CABIN AS A WHOLE: somebody when a seat is taken by a stay that stands; empty only when the observer answers and
// every seat reads empty; else not known ("not known is never read as empty").
func TestTheCabinIsEmptyOnlyWhenEverySeatIsKnownEmpty(t *testing.T) {
	noStay := look(true, cabin.Taken, cabin.Empty, cabin.Empty)
	noStay.Seats[0].Episode = 0
	for name, c := range map[string]struct {
		l    cabin.Look
		want string
	}{
		"the driver in":                     {driverIn, cabinSomebody},
		"somebody in the rear alone":        {rearIn, cabinSomebody},
		"every seat empty":                  {allEmpty, cabinEmpty},
		"one seat not known":                {rearBlind, cabinNotKnown},
		"the observer silent":               {silent, cabinNotKnown},
		"silent, its old seats empty":       {staleSays, cabinNotKnown},
		"answering, no seat told":           {noSeats, cabinNotKnown},
		"taken by no stay that stands":      {noStay, cabinNotKnown},
		"taken beside a seat not known":     {look(true, cabin.NotKnown, cabin.Taken, cabin.Empty), cabinSomebody},
		"nothing ever said (the zero look)": {cabin.Look{}, cabinNotKnown},
	} {
		if got := cabinOf(c.l); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// SOMEBODY SITS WHERE THE CABIN WAS EMPTY, AS FAR AS SHE KNOWS: her core is told the occasion once, with since when it
// was empty: since her last life before this start when the cabin's first word comes soon after it, else since she
// saw it empty. She is told nothing on a guess: not when the cabin was not known in between, not when its first word
// came long after her start, not when she never lived before, not for a second look at the same person.
func TestAnArrivalIsSomebodyWhereTheCabinWasKnownEmpty(t *testing.T) {
	type step struct {
		after time.Duration // her clock moved on by this, then
		l     cabin.Look
		want  float64 // her core told "empty since" this many seconds after her start (negative: before it); 0: not told
	}
	const hour = -3600.0 // her last life: an hour before her start
	for name, c := range map[string]struct {
		lastAlive float64 // seconds relative to her start; 0: never
		steps     []step
	}{
		"the driver sits there at her start: empty since she last ran":                 {hour, []step{{time.Second, driverIn, hour}, {time.Second, driverIn, 0}}},
		"the cabin empty at her start, then the driver: since she last ran":            {hour, []step{{time.Second, allEmpty, 0}, {30 * time.Second, allEmpty, 0}, {time.Second, driverIn, hour}}},
		"CONTROL: the cabin's first word long after her start tells nothing of before": {hour, []step{{time.Second, silent, 0}, {3 * time.Minute, driverIn, 0}}},
		"CONTROL: first word long after her start is 'empty': empty since then only":   {hour, []step{{3 * time.Minute, allEmpty, 0}, {10 * time.Second, driverIn, 180}}},
		"CONTROL: she never lived before: nobody arrived at her start":                 {0, []step{{time.Second, driverIn, 0}}},
		"while she runs: empty, then somebody in the rear":                             {0, []step{{time.Second, driverIn, 0}, {time.Minute, allEmpty, 0}, {time.Hour, allEmpty, 0}, {time.Second, rearIn, 61}}},
		"CONTROL: not known between empty and somebody":                                {0, []step{{time.Second, driverIn, 0}, {time.Minute, allEmpty, 0}, {time.Second, silent, 0}, {time.Second, driverIn, 0}}},
		"CONTROL: a seat no sensor reads: never empty":                                 {0, []step{{time.Second, driverIn, 0}, {time.Minute, rearBlind, 0}, {time.Hour, driverIn, 0}}},
		"CONTROL: the observer silent a moment, the same person still there":           {hour, []step{{time.Second, driverIn, hour}, {time.Second, silent, 0}, {time.Second, driverIn, 0}}},
		"CONTROL: seats of a silent observer that read empty are not an empty cabin":   {0, []step{{time.Second, driverIn, 0}, {time.Minute, staleSays, 0}, {time.Hour, driverIn, 0}}},
		"twice in a run: each arrival once, each with its own emptiness":               {hour, []step{{time.Second, driverIn, hour}, {time.Minute, allEmpty, 0}, {time.Minute, driverIn, 61}, {time.Minute, allEmpty, 0}, {time.Minute, rearIn, 181}}},
	} {
		const start = 1_000_000.0
		clock := start
		told := make(chan float64, 8)
		last := 0.0
		if c.lastAlive != 0 {
			last = start + c.lastAlive
		}
		a := newArrivals(func(since float64) { told <- since }, func() float64 { return clock }, last)
		for i, s := range c.steps {
			clock += s.after.Seconds()
			a.Seen(s.l)
			got := 0.0
			select {
			case since := <-told:
				got = since - start
			case <-time.After(60 * time.Millisecond):
			}
			if got != s.want {
				t.Errorf("%s: step %d: her core told 'empty since' %v s from her start; want %v (0: not told)", name, i+1, got, s.want)
			}
		}
	}
}
