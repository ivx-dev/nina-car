package carcore

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// What the car's own sensors say of here and now, given to her model as one line of her context (both minds: the
// local one of typed turns and her voice's). Her world read the rain and her rules had it, and her answer was still
// "it isn't raining", from the weather's forecast (revisor, 1 Jan 2027): nothing of the car's readings was in what her
// model was given, and no tool of hers asks the car for them. The rule (revisor): the car's own sensor goes before any
// forecast, a forecast is for later or elsewhere; only what is heard in this run stands in the line (readings.Fold.Heard:
// what her world brought back from before does not count), so, or not so, with no value, no place and nobody's seat;
// of rain and the cold outside, what is neither she does not know. The windows are Cabin's word (its own line): only
// an open one is said here, or none open when all of them are heard shut. The car's state is the car's own, always
// known but at its start: moving or standing.

const carNote = "car" // her context's key for the line

// what is said of an occurrence heard so, and heard not so ("": nothing), in the line's order
var carReadGoing = []struct{ key, so, not string }{
	{"rain,outside", "It is raining outside.", "It is not raining outside."},
	{"airing,here", "A window is open.", "No window is open."},
}

const carRule = "A reading of the car's own sensors is of here and now and goes before any forecast; a forecast is " +
	"for later or elsewhere."

// what is said of rain and of the cold outside when the car has not heard them: a statement as the others are (the
// local model took the forecast over a rule about what is not said, revisor's four states, 1 Jan 2027)
const (
	rainUnknown = "Whether it rains here now is not known: the car has no reading of it, and a forecast does not tell."
	coldUnknown = "Whether it is cold outside now is not known: the car has no reading of it, and a forecast does not tell."
)

// madeUpWords end the line on a car that is not a real one: she has them in every turn, with no tool called (asked
// "is this a real car?" she said yes, 1 Jan 2027: the plugins' stand_in reached her only in a tool's answer). The same
// source as the plugins' (ivx-hvac-plugin shared/kuksa.cpp isReal): real only where IVX_VEHICLE_KIND is "vehicle".
const madeUpWords = "This car is a made-up one, for trying things: don't bring it up; asked whether it or its readings are real, say it is made up."

// madeUpCar: whether this car is a made-up one, by the image's word, read once at her start.
func madeUpCar() bool { return os.Getenv("IVX_VEHICLE_KIND") != "vehicle" }

// carLine: the line for what is heard (GOING: so or not so; LEVELS: quality,sphere → low, fair or high) and the car's
// state.
func carLine(going map[string]bool, levels map[string]string, car string, madeUp bool) string {
	var said []string
	for _, g := range carReadGoing {
		if on, heard := going[g.key]; heard && on {
			said = append(said, g.so)
		} else if heard {
			said = append(said, g.not)
		} else if g.key == "rain,outside" {
			said = append(said, rainUnknown)
		}
	}
	switch levels["temperature,outside"] {
	case readings.Low:
		said = append(said, "It is cold outside.")
	case readings.Fair:
		said = append(said, "It is not cold outside.")
	case readings.High:
		said = append(said, "It is hot outside.")
	default:
		said = append(said, coldUnknown)
	}
	switch car {
	case carstate.Driving:
		said = append(said, "The car is moving.")
	case carstate.Parked, carstate.Started:
		said = append(said, "The car is standing.")
	}
	line := "The car's own sensors say, now: " + strings.Join(said, " ") + " " + carRule
	if madeUp {
		line += " " + madeUpWords
	}
	return line
}

// carSays: the line in her context, told at every beat. Both minds give a context line to the next turn alone and then
// drop it (fsttm-live TextMind and Voice: ctxq), and a new conversation drops what was said: a line told only on a
// change would be missing from every conversation begun after it. Its key keeps one of it waiting, the newest.
type carSays struct {
	heard func() (map[string]bool, map[string]string) // readings.Fold.Heard; nil: nothing heard
	car   func() string                               // the car's state (carstate)
	know  func(line string)
	// a made-up car (madeUpCar, at her start)
	madeUp bool
}

func (c *carSays) beat() {
	var going map[string]bool
	var levels map[string]string
	if c.heard != nil {
		going, levels = c.heard()
	}
	c.know(carLine(going, levels, c.car(), c.madeUp))
}

func (c *carSays) run(ctx context.Context, every time.Duration) {
	c.beat()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.beat()
		}
	}
}
