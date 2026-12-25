// Package cabin is who sits where in the car, as her host keeps it: the Vehicle Observer asked for the seats, and the
// fold that keeps the stays (her world in the car, step 2; s-6cc9d47a, after nina-car-plugin world/provide.py's
// Cabin, the contract as code).
//
// Presence only, never who. A STAY is one unbroken stretch of somebody in a seat, and what a person said belongs to
// their stay and goes with it. So the two errors are not equal: a stay ended too early costs a question asked once
// more; a stay kept too long hands the next person in that seat the last one's words. Whenever it is not certain
// that the same stretch goes on, the stay has ended.
//
// A stay ends when the observer's number for it changes, when the seat reads empty or is not known, when the
// observer's source becomes another (another vehicle session), when the observer has not answered for Valid, and
// with her own process: nothing of a stay is kept over her start. Nothing here smooths a seat (ruled: the observer
// reports what the vehicle says, and a flicker is mended at the source that knows the sensor).
//
// NOTHING OF A SEAT IS FOR A LOG (the observer's model, ivx manifests/vehicle_observer.art): her log has whether the
// observer answers, its source's name and how many seats the car's map has, and no position's reading.
package cabin

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	theia "github.com/perotheia/theia/go"

	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
)

// What a seat reads, as her rules name it (the contract's seat_occupancy). Not known is never read as empty.
const (
	Taken    = "taken"
	Empty    = "empty"
	NotKnown = "not_known"
)

// How the observer is asked. It is asked every Every; an answer of it stands for Valid by her own clock (the car's
// map's occupancy.valid_ms, nina-car-plugin world/car.map.yaml: her host reads no map yet, it comes with the cabin's
// package, and until then this is the number's one place in her host). How fresh the observer's own knowledge is,
// is the observer's matter: a seat nobody told it of for 3 s it says is not known. So a vehicle's signal that died
// reads not known here after at most those 3 s and one question of hers; the observer itself gone, after Valid.
const (
	Every = time.Second
	Valid = 3000 * time.Millisecond
	wait  = 700 * time.Millisecond
)

// Seat is one position of the car's map at one moment.
type Seat struct {
	Position  string // the car's map's own name: "driver_seat", "front_seat", "rear_seat"
	Occupancy string // Taken, Empty or NotKnown
	// Episode: her own number of the stay there, never given twice; 0: no stay (the seat is not taken)
	Episode uint64
}

type seat struct {
	occupancy string
	stay      uint64 // the observer's number of the stay: evidence, never passed on
	episode   uint64
}

// Fold keeps the stays over the observer's answers. The zero value is a cabin nobody has told her of.
type Fold struct {
	Now func() time.Time // nil: the clock

	mu     sync.Mutex
	at     time.Time // her last answer of the observer, by her clock
	source vo.CarAreaSource
	seats  map[string]*seat
	last   uint64 // the highest episode given
}

func (f *Fold) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func (s *seat) end(occupancy string) { s.occupancy, s.stay, s.episode = occupancy, 0, 0 }

// lapse: with no answer for Valid (or one stamped after now) every stay has ended and no seat is known. Under mu.
func (f *Fold) lapse(now time.Time) {
	if age := now.Sub(f.at); age > Valid || age < 0 {
		for _, s := range f.seats {
			s.end(NotKnown)
		}
	}
}

// Source: the observer's word for where its readings come from, as her log names it; "" when it named none.
func Source(s vo.CarAreaSource) string {
	switch s {
	case vo.CarAreaSource_CarAreaSource_CAR_AREA_VEHICLE:
		return "vehicle"
	case vo.CarAreaSource_CarAreaSource_CAR_AREA_SIMULATED:
		return "simulated"
	case vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN:
		return "stand_in"
	}
	return ""
}

// Take takes one answer of the observer.
func (f *Fold) Take(a *vo.CabinSeats) {
	now := f.now()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seats == nil {
		f.seats = map[string]*seat{}
	}
	f.lapse(now)
	if a.GetSource() != f.source { // another vehicle session: nothing is carried over
		for _, s := range f.seats {
			s.end(NotKnown)
		}
	}
	f.source, f.at = a.GetSource(), now
	named := Source(f.source) != "" // a source nobody named tells nothing
	said := map[string]int{}
	for _, r := range a.GetSeat() {
		said[r.GetPosition()]++
	}
	for _, r := range a.GetSeat() {
		p := r.GetPosition()
		if p == "" {
			continue
		}
		s := f.seats[p]
		if s == nil {
			s = &seat{occupancy: NotKnown}
			f.seats[p] = s
		}
		switch {
		case !named, said[p] != 1: // a seat said twice in one answer is not known
			s.end(NotKnown)
		case r.GetOccupancy() == vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN && r.GetStay() != 0:
			if s.stay != r.GetStay() { // nobody was known there (its number is 0 then), or the observer saw another stay
				f.last = max(f.last+1, uint64(max(now.UnixMilli(), 0)))
				s.episode = f.last
			}
			s.occupancy, s.stay = Taken, r.GetStay()
		case r.GetOccupancy() == vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY:
			s.end(Empty)
		default: // not known, a word her build does not know, or taken without a stay's number
			s.end(NotKnown)
		}
	}
	for p, s := range f.seats { // every seat each time: one that is not said is not known
		if said[p] == 0 {
			s.end(NotKnown)
		}
	}
}

// Look is one look at the cabin: every seat she was ever told of, by position; the observer's source ("" none
// named, or no answer yet); whether an answer of the observer stands now; and how old her last answer of it is by
// her clock (Never: none yet).
type Look struct {
	Seats   []Seat
	Source  string
	Answers bool
	Age     time.Duration
}

// Never is the age of an answer that never came.
const Never = time.Duration(-1)

// Present: somebody sits at that position now, by a stay that stands.
func (l Look) Present(position string) bool {
	for _, s := range l.Seats {
		if s.Position == position {
			return s.Occupancy == Taken && s.Episode != 0
		}
	}
	return false
}

// Look: one look at the cabin, now.
func (f *Fold) Look() Look {
	now := f.now()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lapse(now)
	l := Look{Source: Source(f.source), Age: Never}
	for p, s := range f.seats {
		l.Seats = append(l.Seats, Seat{Position: p, Occupancy: s.occupancy, Episode: s.episode})
	}
	slices.SortFunc(l.Seats, func(a, b Seat) int { return strings.Compare(a.Position, b.Position) })
	if !f.at.IsZero() {
		l.Age = now.Sub(f.at)
	}
	l.Answers = l.Age >= 0 && l.Age <= Valid
	return l
}

// Read: Look's seats, source and whether an answer stands.
func (f *Fold) Read() (seats []Seat, source string, answers bool) {
	l := f.Look()
	return l.Seats, l.Source, l.Answers
}

// Watch asks the observer at its pace and gives its answers to the fold.
type Watch struct {
	// Ask: the observer's answer now. An error: nobody answered. It ends with its context.
	Ask  func(ctx context.Context) (*vo.CabinSeats, error)
	Fold *Fold
	// Changed: what her log says of the seats' source is something else: whether the observer answers, its source's
	// name, and how many seats the car's map has. Nothing of a seat's reading. Called from Poll.
	Changed func(answers bool, source string, seats int)
	// Seen: each look at the cabin after the observer was asked, answered or not (who reads the cabin as a whole: an
	// arrival). Called from Poll; nothing of it is for a log.
	Seen func(Look)

	mu   sync.Mutex
	told [3]any
	once bool
}

// Poll asks once and tells what changed since it last told.
func (w *Watch) Poll(ctx context.Context) {
	if a, err := w.Ask(ctx); err == nil {
		w.Fold.Take(a)
	}
	l := w.Fold.Look()
	if w.Seen != nil {
		w.Seen(l)
	}
	seats, source, answers := l.Seats, l.Source, l.Answers
	if !answers {
		source, seats = "", nil
	}
	now := [3]any{answers, source, len(seats)}
	w.mu.Lock()
	same := w.once && now == w.told
	w.told, w.once = now, true
	w.mu.Unlock()
	if !same && w.Changed != nil {
		w.Changed(answers, source, len(seats))
	}
}

// Run asks at her start and then every Every, until ctx ends.
func (w *Watch) Run(ctx context.Context) error {
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		w.Poll(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// The ledger's address of the Vehicle Observer (ivx manifests/vehicle_observer.art).
const observerType = 0xd0495201

// AskObserver is Ask for the Vehicle Observer's CabinSeating.SeatsGet, at the ledger's address, moved as every node
// of a second stack on one host is (theia.Peer). The seats are for her core alone: ivx's check refuses a plugin whose
// model asks for them.
func AskObserver() func(ctx context.Context) (*vo.CabinSeats, error) {
	return askAt(theia.Peer("vehicle_observer", theia.Addr{Type: observerType}))
}

func askAt(ref *theia.Ref) func(ctx context.Context) (*vo.CabinSeats, error) {
	return func(ctx context.Context) (*vo.CabinSeats, error) {
		c, cancel := context.WithTimeout(ctx, wait) // nobody there: no other sign than this deadline
		defer cancel()
		return theia.Call[*vo.CabinSeats](c, ref, &vo.CabinSeatsGet{})
	}
}
