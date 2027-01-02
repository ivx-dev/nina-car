// Package voicefrom is where the voice of an utterance came from, as her host asks it of the car's audio service and
// judges the answer: one direction for the whole utterance, or none.
//
// The audio service has the microphone array (ivx-hmi audiod/README.md, "Where it hears a voice"): a few times a second,
// while the array hears a voice, it notes from where, and keeps that for some seconds in its memory. Her host asks once,
// when an utterance has ended, for what was noted within it.
//
// NOTHING OF A DIRECTION IS FOR A LOG, a file or her mind: her log has whether the service answers and whether a stand-in
// does. Which directions are the wheel's place is the unit's own table (carcore wheelplace.go), and nothing here says who
// anybody is.
package voicefrom

import (
	"context"
	"math"
	"sync"
	"time"

	theia "github.com/perotheia/theia/go"
	"golang.org/x/sys/unix"

	hf "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/heard_from"
)

// When an utterance's readings are one direction. Two people of one car who speak into each other's words, a reading from
// before the array had turned to the voice, a wall's echo: none of them may make a rider the driver, so what is not
// clearly one direction is none. The numbers
// are to be measured in a cabin; until then they err on the side of none.
const (
	// Fewest readings: one alone agrees with itself.
	Fewest = 2
	// Spread: a reading agrees with another that is no further from it than this, in degrees.
	Spread = 20.0
	// Share: of the readings, at least so many agree with one of them. Of two or three: all.
	Share = 0.75
)

// wait: how long the audio service has for its answer (ivx manifests/heard_from.art: 100 ms at most).
const wait = 100 * time.Millisecond

// One: the one direction of an utterance's readings, in degrees from 0 to below 360; false: they have none.
func One(readings []float64) (float64, bool) {
	if len(readings) < Fewest {
		return 0, false
	}
	var best []float64
	for _, r := range readings {
		var with []float64
		for _, o := range readings {
			if apart(r, o) <= Spread {
				with = append(with, o)
			}
		}
		if len(with) > len(best) {
			best = with
		}
	}
	if float64(len(best)) < Share*float64(len(readings)) {
		return 0, false
	}
	var x, y float64
	for _, d := range best {
		sin, cos := math.Sincos(d * math.Pi / 180)
		x, y = x+cos, y+sin
	}
	deg := math.Atan2(y, x) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	return math.Mod(deg, 360), true
}

// apart: how far two directions are from each other, the short way round.
func apart(a, b float64) float64 { return math.Abs(math.Remainder(a-b, 360)) }

// Asker asks the audio service about one utterance after the other.
type Asker struct {
	// Ask: the service's answer about the time between two moments, in ms of CLOCK_MONOTONIC. An error: nobody answered.
	Ask func(ctx context.Context, begins, ends uint64) (*hf.HeardAnswer, error)
	// Changed: what her log says is something else: whether the service answers, and whether a stand-in says it (the
	// emulator's file). Nothing of a direction.
	Changed func(answers, standIn bool)

	mu   sync.Mutex
	told [2]bool
	once bool
}

// Direction is her dialogue's Direction (fsttm-live dialogue.Dialogue).
func (a *Asker) Direction(ctx context.Context, begins, ends time.Time) (float64, bool) {
	c, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	from, to := monotonic(begins), monotonic(ends)
	answer, err := a.Ask(c, from, to)
	a.tell(err == nil, answer.GetStandIn())
	if err != nil {
		return 0, false
	}
	var in []float64
	for _, r := range answer.GetReadings() {
		if r.GetDegrees() < 360 && uint64(r.GetBeforeMs()) <= to-from {
			in = append(in, float64(r.GetDegrees()))
		}
	}
	return One(in)
}

func (a *Asker) tell(answers, standIn bool) {
	now := [2]bool{answers, standIn}
	a.mu.Lock()
	same := a.once && a.told == now
	a.told, a.once = now, true
	a.mu.Unlock()
	if !same && a.Changed != nil {
		a.Changed(answers, standIn)
	}
}

// monotonic: a moment of her process's clock as the kernel's CLOCK_MONOTONIC has it, in ms: the clock both processes
// have.
func monotonic(at time.Time) uint64 {
	var now unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC, &now) != nil {
		return 0
	}
	return uint64(max(time.Duration(now.Nano())-time.Since(at), 0) / time.Millisecond)
}

// The ledger's address of the audio service's node for her core (ivx manifests/heard_from.art).
const seatPortType = 0xd0495308

// AskAudio is Asker.Ask for the car's audio service, at the ledger's address, moved as every node of a second stack on one
// host is (theia.Peer).
func AskAudio() func(ctx context.Context, begins, ends uint64) (*hf.HeardAnswer, error) {
	return askAt(theia.Peer("seat_port", theia.Addr{Type: seatPortType}))
}

func askAt(ref *theia.Ref) func(ctx context.Context, begins, ends uint64) (*hf.HeardAnswer, error) {
	return func(ctx context.Context, begins, ends uint64) (*hf.HeardAnswer, error) {
		return theia.Call[*hf.HeardAnswer](ctx, ref, &hf.HeardFrom{Begins: begins, Ends: ends})
	}
}
