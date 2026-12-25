package carcore

// Her greeting in the car (ivx-controller's orders for her core, "her moods run in the car: her look, temperament,
// greeting"; its ruling of 25 December 2026: "go on; behind -temperament, off as a car ships, as her moods are").
//
// In Nina Live a radar tells her that somebody came in after the place was empty. A car has no radar: it knows from
// its seats (cabin: the Vehicle Observer's answers) that the cabin is empty, or that somebody sits. Here that becomes
// the one occasion her core takes from a host (nina-core Core.Arrived): somebody sits where, as far as she knows, the
// cabin was empty, and since when. Whether she greets is her core's, as everywhere: her own setting (off until the
// person turns it on, on her settings' page where her moods run), her mood against her temperament file's thresholds,
// the file's greet_after against how long it was empty, and her rules (quiet, do not disturb).
//
// WHAT COUNTS:
//   - somebody: a seat is taken, by a stay that stands;
//   - empty: the observer answers and EVERY seat of the car's map reads empty. A seat not known is never read as
//     empty, so a car with a seat no sensor reads never knows its cabin empty while she runs;
//   - anything else is not known, and what was known of an empty cabin stands no longer: she greets nobody on a
//     guess. The error left is the quiet one (somebody who got in is not greeted).
//
// AT HER START she cannot have seen the cabin empty, and a car's unit is off while the car stands: the cabin counts
// as empty since her last life before this start (her log's newest row), if the cabin's first word comes within
// arrivalAtStart of it. She was started anew while driving: that row is seconds old, and nobody is greeted. Her log
// may have been silent for a while before she stopped, so that length errs to the long side by that silence.
//
// NOTHING OF A SEAT IS FOR A LOG: nothing here writes a row. Her core's own row of a greeting says whether she spoke
// (presence/greeting {said}), and her rules' question of that moment is in her log as every question is.

import (
	"context"
	"sync"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// arrivalAtStart: for how long after her start the cabin's first word still tells of the time before it.
const arrivalAtStart = 2 * time.Minute

// What the cabin is, for an arrival.
const (
	cabinSomebody = "somebody"
	cabinEmpty    = "empty"
	cabinNotKnown = ""
)

// cabinOf: what a look at the cabin says of it as a whole.
func cabinOf(l cabin.Look) string {
	if !l.Answers {
		return cabinNotKnown
	}
	empty := len(l.Seats) > 0
	for _, s := range l.Seats {
		if s.Occupancy == cabin.Taken && s.Episode != 0 {
			return cabinSomebody
		}
		if s.Occupancy != cabin.Empty {
			empty = false
		}
	}
	if empty {
		return cabinEmpty
	}
	return cabinNotKnown
}

// arrivals turns looks at the cabin into her core's occasion. The zero value knows nothing; newArrivals is her
// start's.
type arrivals struct {
	Arrived func(emptySince float64) // her core's (Core.Arrived), on a goroutine of its own: her rules are asked
	Now     func() float64

	mu      sync.Mutex
	started float64 // her start
	empty   float64 // since when the cabin is empty as far as she knows; 0: not known
	known   bool    // the cabin was known, as empty or with somebody, since her start
}

// newArrivals: her start. lastAlive: her last life before it (0: never, or not known).
func newArrivals(arrived func(float64), now func() float64, lastAlive float64) *arrivals {
	return &arrivals{Arrived: arrived, Now: now, started: now(), empty: lastAlive}
}

// Seen takes one look at the cabin (cabin.Watch.Seen: about once a second).
func (a *arrivals) Seen(l cabin.Look) {
	now, what := a.Now(), cabinOf(l)
	a.mu.Lock()
	if !a.known && now-a.started > arrivalAtStart.Seconds() {
		a.empty = 0 // the cabin's first word came too late to tell of the time before her start
	}
	since := 0.0
	switch what {
	case cabinSomebody: // told once: with somebody there no emptiness stands, so the next look tells nothing
		since = a.empty
		a.known, a.empty = true, 0
	case cabinEmpty:
		if a.empty == 0 {
			a.empty = now
		}
		a.known = true
	default:
		if a.known {
			a.empty = 0 // not certain any more: an empty cabin stands no longer
		}
	}
	a.mu.Unlock()
	if since > 0 && a.Arrived != nil {
		go a.Arrived(since)
	}
}

// lastAlive: the time of her log's newest row, read at her start before she writes one (0: an empty log).
func lastAlive(ctx context.Context, l *nlog.Log) float64 {
	last := 0.0
	for _, stream := range core.HistoryStreams {
		if at, ok, err := l.LastAt(ctx, stream); err == nil && ok && at > last {
			last = at
		}
	}
	return last
}
