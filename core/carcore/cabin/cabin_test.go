package cabin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	"golang.org/x/sys/unix"

	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
)

const (
	vehicle = vo.CarAreaSource_CarAreaSource_CAR_AREA_VEHICLE
	standIn = vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN
	taken   = vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN
	empty   = vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY
	unknown = vo.SeatOccupancy_SeatOccupancy_SEAT_NOT_KNOWN
)

func at(position string, o vo.SeatOccupancy, stay uint64) *vo.CabinSeat {
	return &vo.CabinSeat{Position: position, Occupancy: o, Stay: stay}
}

func answer(source vo.CarAreaSource, seats ...*vo.CabinSeat) *vo.CabinSeats {
	return &vo.CabinSeats{Source: source, Seat: seats}
}

// the contract's three seats: the driver's and the front seat taken, the rear seat empty
func three() *vo.CabinSeats {
	return answer(vehicle, at("driver_seat", taken, 11), at("front_seat", taken, 12), at("rear_seat", empty, 0))
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }
func (c *clock) pass(d time.Duration) {
	c.t = c.t.Add(d)
}

// read: the fold as "position=occupancy" lines, and the episode of each position.
func read(f *Fold) (string, map[string]uint64) {
	seats, _, _ := f.Read()
	var out []string
	episodes := map[string]uint64{}
	for _, s := range seats {
		out = append(out, s.Position+"="+s.Occupancy)
		episodes[s.Position] = s.Episode
		if (s.Occupancy == Taken) != (s.Episode != 0) {
			out = append(out, fmt.Sprintf("!%s %s with episode %d", s.Position, s.Occupancy, s.Episode))
		}
	}
	return strings.Join(out, " "), episodes
}

// A STAY IS ONE UNBROKEN STRETCH OF TAKEN (the contract's case, nina-car-plugin world/test_world.py): the same
// answer again is the same stay; a seat that is not known for one answer has ended its stay, and the same person back
// is a new one, also with the observer's old number; the seat beside it never blinked and keeps its stay. A seat read
// empty ends its stay. And what the observer's number adds: two answers both taken with another number are two stays.
func TestAStayIsOneUnbrokenStretchOfTaken(t *testing.T) {
	c := &clock{t: time.Unix(2000, 0)}
	f := &Fold{Now: c.now}
	if got, _ := read(f); got != "" {
		t.Errorf("before any answer: %q", got)
	}
	f.Take(three())
	got, first := read(f)
	if got != "driver_seat=taken front_seat=taken rear_seat=empty" || first["driver_seat"] == first["front_seat"] {
		t.Fatalf("the first answer: %s %v", got, first)
	}
	c.pass(Every)
	f.Take(three())
	if got, again := read(f); got != "driver_seat=taken front_seat=taken rear_seat=empty" || again["front_seat"] != first["front_seat"] || again["driver_seat"] != first["driver_seat"] {
		t.Errorf("the same answer again is the same stays: %s %v, first %v", got, again, first)
	}
	c.pass(Every)
	f.Take(answer(vehicle, at("driver_seat", taken, 11), at("front_seat", unknown, 0), at("rear_seat", empty, 0)))
	if got, _ := read(f); got != "driver_seat=taken front_seat=not_known rear_seat=empty" {
		t.Errorf("the front seat not known: %s", got)
	}
	c.pass(Every)
	f.Take(three()) // the observer's number for the front seat is the old one: her stay ended all the same
	got, back := read(f)
	if got != "driver_seat=taken front_seat=taken rear_seat=empty" || back["front_seat"] == first["front_seat"] || back["front_seat"] == 0 {
		t.Errorf("back in the front seat is a new stay: %s %v, first %v", got, back, first)
	}
	if back["driver_seat"] != first["driver_seat"] {
		t.Errorf("the driver's seat never blinked: %v, first %v", back, first)
	}
	c.pass(Every)
	f.Take(answer(vehicle, at("driver_seat", taken, 11), at("front_seat", empty, 0), at("rear_seat", empty, 0)))
	if got, _ := read(f); got != "driver_seat=taken front_seat=empty rear_seat=empty" {
		t.Errorf("the front seat empty: %s", got)
	}
	// both answers say taken, with another number: somebody else sat down between two questions
	c.pass(Every)
	f.Take(answer(vehicle, at("driver_seat", taken, 31), at("front_seat", empty, 0), at("rear_seat", empty, 0)))
	if got, other := read(f); got != "driver_seat=taken front_seat=empty rear_seat=empty" || other["driver_seat"] == first["driver_seat"] {
		t.Errorf("the observer's number changed: %s %v, first %v", got, other, first)
	}
	// CONTROL: the same number again is the same stay
	_, before := read(f)
	c.pass(Every)
	f.Take(answer(vehicle, at("driver_seat", taken, 31), at("front_seat", empty, 0), at("rear_seat", empty, 0)))
	if _, after := read(f); after["driver_seat"] != before["driver_seat"] {
		t.Errorf("CONTROL: the same number, another stay: %v then %v", before, after)
	}
}

// ANOTHER VEHICLE SESSION ENDS EVERY STAY (the contract's case): the observer's source became another. And a source
// nobody named tells nothing: every seat is not known, also one it says is taken.
func TestAnotherSourceEndsEveryStayAndAnUnnamedOneTellsNothing(t *testing.T) {
	c := &clock{t: time.Unix(3000, 0)}
	f := &Fold{Now: c.now}
	f.Take(three())
	_, a := read(f)
	c.pass(Every)
	other := three()
	other.Source = standIn
	f.Take(other)
	got, b := read(f)
	if got != "driver_seat=taken front_seat=taken rear_seat=empty" || b["front_seat"] == a["front_seat"] || b["driver_seat"] == a["driver_seat"] {
		t.Errorf("another source: %s %v, before %v", got, b, a)
	}
	if _, source, _ := f.Read(); source != "stand_in" {
		t.Errorf("its name: %q", source)
	}
	for _, unnamed := range []vo.CarAreaSource{vo.CarAreaSource_CarAreaSource_CAR_AREA_SOURCE_UNKNOWN, vo.CarAreaSource(9)} {
		c.pass(Every)
		none := three()
		none.Source = unnamed
		f.Take(none)
		if got, _ := read(f); got != "driver_seat=not_known front_seat=not_known rear_seat=not_known" {
			t.Errorf("source %d: %s", unnamed, got)
		}
		if _, source, answers := f.Read(); source != "" || !answers {
			t.Errorf("source %d: named %q, answers %v", unnamed, source, answers)
		}
		c.pass(Every)
		f.Take(three()) // CONTROL: named again, the seats are read again
		if got, _ := read(f); got != "driver_seat=taken front_seat=taken rear_seat=empty" {
			t.Errorf("CONTROL after source %d: %s", unnamed, got)
		}
	}
}

// WHEN NOBODY ANSWERS, an answer stands for as long as it is valid and no longer: then no seat is known, every stay
// has ended, and the same people (the observer's same numbers) are new stays when it answers again. An answer stamped
// after now (her clock set back) stands for nothing.
func TestNobodyAnswersEndsEveryStay(t *testing.T) {
	c := &clock{t: time.Unix(4000, 0)}
	f := &Fold{Now: c.now}
	f.Take(three())
	_, first := read(f)
	c.pass(Valid)
	if got, still := read(f); got != "driver_seat=taken front_seat=taken rear_seat=empty" || still["front_seat"] != first["front_seat"] {
		t.Errorf("CONTROL: an answer exactly as old as it is valid: %s", got)
	}
	if _, _, answers := f.Read(); !answers {
		t.Error("CONTROL: it answers")
	}
	c.pass(time.Millisecond)
	if got, _ := read(f); got != "driver_seat=not_known front_seat=not_known rear_seat=not_known" {
		t.Errorf("an answer older than it is valid: %s", got)
	}
	if _, _, answers := f.Read(); answers {
		t.Error("it is said to answer")
	}
	// it answers again before anybody read: the stays ended all the same
	g := &Fold{Now: c.now}
	g.Take(three())
	_, gFirst := read(g)
	c.pass(Valid + time.Millisecond)
	g.Take(three())
	if _, gBack := read(g); gBack["front_seat"] == gFirst["front_seat"] || gBack["driver_seat"] == gFirst["driver_seat"] {
		t.Errorf("silence longer than an answer is valid, never read in between: the stays went on: %v then %v", gFirst, gBack)
	}
	f.Take(three())
	got, back := read(f)
	if got != "driver_seat=taken front_seat=taken rear_seat=empty" || back["front_seat"] == first["front_seat"] || back["driver_seat"] == first["driver_seat"] {
		t.Errorf("it answers again: %s %v, first %v", got, back, first)
	}
	c.pass(-time.Hour)
	if got, _ := read(f); got != "driver_seat=not_known front_seat=not_known rear_seat=not_known" {
		t.Errorf("an answer stamped after now: %s", got)
	}
}

// What the observer says that is not a reading is not known and never empty: a seat it leaves out of an answer
// (it lists every seat each time), a seat said twice, taken without a stay's number, a word her build does not
// know. A position without a name is nobody's. The other seats are read as they are said.
func TestWhatIsNotAReadingIsNotKnown(t *testing.T) {
	for what, front := range map[string][]*vo.CabinSeat{
		"left out":                     nil,
		"said twice":                   {at("front_seat", taken, 12), at("front_seat", taken, 12)},
		"said twice, once empty":       {at("front_seat", empty, 0), at("front_seat", taken, 12)},
		"taken with no number":         {at("front_seat", taken, 0)},
		"a word her build has not got": {at("front_seat", vo.SeatOccupancy(7), 12)},
	} {
		c := &clock{t: time.Unix(5000, 0)}
		f := &Fold{Now: c.now}
		f.Take(three())
		c.pass(Every)
		seats := append([]*vo.CabinSeat{at("driver_seat", taken, 11), at("", taken, 77)}, front...)
		f.Take(answer(vehicle, append(seats, at("rear_seat", empty, 0))...))
		if got, _ := read(f); got != "driver_seat=taken front_seat=not_known rear_seat=empty" {
			t.Errorf("%s: %s", what, got)
		}
	}
}

// HER NUMBER OF A STAY IS NEVER GIVEN TWICE: over every stay of a long run, and after her own start again, when the
// fold is new and nothing of a stay is kept (a later clock, as a start is).
func TestAnEpisodesNumberIsNeverGivenTwice(t *testing.T) {
	c := &clock{t: time.Unix(6000, 0)}
	seen := map[uint64]bool{}
	var highest uint64
	run := func(f *Fold) {
		for i := 0; i < 50; i++ {
			c.pass(time.Millisecond) // faster than her clock's milliseconds tell apart
			f.Take(answer(vehicle, at("driver_seat", taken, uint64(100+i)), at("front_seat", taken, uint64(200+i/2)), at("rear_seat", taken, 300)))
			seats, _, _ := f.Read()
			for _, s := range seats {
				if s.Episode == 0 {
					t.Fatalf("%s taken with no stay", s.Position)
				}
				highest = max(highest, s.Episode)
				seen[s.Episode] = true
			}
		}
	}
	f := &Fold{Now: c.now}
	run(f)
	if len(seen) != 50+25+1 {
		t.Fatalf("%d numbers for 76 stays", len(seen))
	}
	before := highest
	c.pass(2 * time.Second) // her process starts again
	g := &Fold{Now: c.now}
	if got, _ := read(g); got != "" {
		t.Errorf("a new start knows of a seat: %s", got)
	}
	g.Take(answer(vehicle, at("driver_seat", taken, 100)))
	seats, _, _ := g.Read()
	if len(seats) != 1 || seats[0].Episode <= before || seen[seats[0].Episode] {
		t.Errorf("after her start: %v, the highest before was %d", seats, before)
	}
}

// What is read is hers to keep: changing it changes nothing of the fold.
func TestAReadIsACopy(t *testing.T) {
	f := &Fold{}
	f.Take(three())
	seats, _, _ := f.Read()
	seats[0].Occupancy, seats[0].Episode = Empty, 0
	if got, _ := read(f); got != "driver_seat=taken front_seat=taken rear_seat=empty" {
		t.Errorf("after changing what was read: %s", got)
	}
}

// The watch gives the observer's answers to the fold and tells what her log says: whether it answers, its source's
// name, how many seats there are; once for each change, and nothing of a seat's reading (the same seats with other
// people tell nothing).
func TestTheWatchTellsOfTheSourceAndNothingOfASeat(t *testing.T) {
	c := &clock{t: time.Unix(7000, 0)}
	var a *vo.CabinSeats
	var told []string
	w := &Watch{Fold: &Fold{Now: c.now},
		Ask: func(context.Context) (*vo.CabinSeats, error) {
			if a == nil {
				return nil, errors.New("no route to host")
			}
			return a, nil
		},
		Changed: func(answers bool, source string, seats int) {
			told = append(told, fmt.Sprintf("%v/%s/%d", answers, source, seats))
		}}
	step := func(what string, pass time.Duration, say *vo.CabinSeats, want string) {
		t.Helper()
		c.pass(pass)
		a, told = say, nil
		w.Poll(context.Background())
		if got := strings.Join(told, " | "); got != want {
			t.Errorf("%s: told %q, want %q", what, got, want)
		}
	}
	step("her start, nobody answers", 0, nil, "false//0")
	step("still nobody", Every, nil, "")
	step("it answers", Every, three(), "true/vehicle/3")
	step("the same", Every, three(), "")
	step("other people in the same seats", Every, answer(vehicle, at("driver_seat", empty, 0), at("front_seat", taken, 99), at("rear_seat", taken, 98)), "")
	step("one question lost", Every, nil, "")
	step("lost for as long as an answer is valid", Valid-Every, nil, "")
	step("and longer", time.Millisecond, nil, "false//0")
	other := three()
	other.Source = standIn
	step("back, from another source", Every, other, "true/stand_in/3")
	if got, _ := read(w.Fold); got != "driver_seat=taken front_seat=taken rear_seat=empty" {
		t.Errorf("the fold has what the watch was answered: %s", got)
	}
}

// With a real node at the observer's address: SeatsGet is asked and answered on the wire, and with nobody there the
// question ends in time, with an error.
func TestTheObserverIsAskedOnTheWire(t *testing.T) {
	fd, err := unix.Socket(unix.AF_TIPC, unix.SOCK_RDM, 0)
	if err != nil {
		t.Skipf("no TIPC here (modprobe tipc): %v", err)
	}
	unix.Close(fd)
	base := 19100 + uint32(os.Getpid()%400)*20
	ask := askAt(theia.NewRef("vehicle_observer", theia.Addr{Type: observerType, Instance: base}))
	began := time.Now()
	if a, err := ask(context.Background()); err == nil || time.Since(began) > 3*wait {
		t.Fatalf("nobody at its address: %v %v after %v, want an error within the wait", a, err, time.Since(began))
	}
	var mu sync.Mutex
	say := three()
	p := theia.NewProcess("observer_standin")
	n := p.Node("vehicle_observer", theia.Addr{Type: observerType, Instance: base})
	theia.OnCall(n, func(*vo.CabinSeatsGet) (*vo.CabinSeats, error) {
		mu.Lock()
		defer mu.Unlock()
		return say, nil
	})
	up := make(chan bool)
	n.OnInit(func() error { close(up); return nil })
	done := make(chan int, 1)
	go func() { done <- p.Run() }()
	select {
	case <-up:
	case <-time.After(10 * time.Second):
		t.Fatal("the stand-in did not start")
	}
	defer func() { p.Stop(); <-done }()
	var told []string
	w := &Watch{Fold: &Fold{}, Ask: ask, Changed: func(answers bool, source string, seats int) {
		told = append(told, fmt.Sprintf("%v/%s/%d", answers, source, seats))
	}}
	w.Poll(context.Background())
	if got, _ := read(w.Fold); got != "driver_seat=taken front_seat=taken rear_seat=empty" || strings.Join(told, " ") != "true/vehicle/3" {
		t.Errorf("asked on the wire: %s, told %v", got, told)
	}
	mu.Lock()
	say = answer(vehicle, at("driver_seat", taken, 11), at("front_seat", empty, 0), at("rear_seat", taken, 40))
	mu.Unlock()
	w.Poll(context.Background())
	if got, _ := read(w.Fold); got != "driver_seat=taken front_seat=empty rear_seat=taken" {
		t.Errorf("the next answer: %s", got)
	}
}

// Run asks at her start, at once, and goes on until its context ends.
func TestTheSeatsAreAskedAtHerStart(t *testing.T) {
	asked := make(chan struct{}, 64)
	w := &Watch{Fold: &Fold{}, Ask: func(context.Context) (*vo.CabinSeats, error) { asked <- struct{}{}; return three(), nil }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	for i, within := range []time.Duration{200 * time.Millisecond, 3 * time.Second} {
		select {
		case <-asked:
		case <-time.After(within):
			t.Fatalf("question %d not asked within %v", i+1, within)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("it did not end with its context")
	}
}
