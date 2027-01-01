package carcore

import (
	"context"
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
	"for later or elsewhere. Of rain and the cold outside, what is said here neither as so nor as not so you do not " +
	"know: say so."

// carLine: the line for what is heard (GOING: so or not so; LEVELS: quality,sphere → low, fair or high) and the car's
// state.
func carLine(going map[string]bool, levels map[string]string, car string) string {
	var said []string
	for _, g := range carReadGoing {
		if on, heard := going[g.key]; heard && on {
			said = append(said, g.so)
		} else if heard {
			said = append(said, g.not)
		}
	}
	switch levels["temperature,outside"] {
	case readings.Low:
		said = append(said, "It is cold outside.")
	case readings.Fair:
		said = append(said, "It is not cold outside.")
	case readings.High:
		said = append(said, "It is hot outside.")
	}
	switch car {
	case carstate.Driving:
		said = append(said, "The car is moving.")
	case carstate.Parked, carstate.Started:
		said = append(said, "The car is standing.")
	}
	if len(said) == 0 {
		return "The car's own sensors have said nothing of this yet. " + carRule
	}
	return "The car's own sensors say, now: " + strings.Join(said, " ") + " " + carRule
}

// carSays: the line in her context, told at every beat. Both minds give a context line to the next turn alone and then
// drop it (fsttm-live TextMind and Voice: ctxq), and a new conversation drops what was said: a line told only on a
// change would be missing from every conversation begun after it. Its key keeps one of it waiting, the newest.
type carSays struct {
	heard func() (map[string]bool, map[string]string) // readings.Fold.Heard; nil: nothing heard
	car   func() string                               // the car's state (carstate)
	know  func(line string)
}

func (c *carSays) beat() {
	var going map[string]bool
	var levels map[string]string
	if c.heard != nil {
		going, levels = c.heard()
	}
	c.know(carLine(going, levels, c.car()))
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
