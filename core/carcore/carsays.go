package carcore

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// What the car's own sensors say of here and now, given to her model as one line of her context (both minds: the
// local one of typed turns and her voice's). Her world read the rain and her rules had it, and her answer was still
// "it isn't raining", from the weather's forecast (revisor, 1 Jan 2027): nothing of the car's readings was in what her
// model was given, and no tool of hers asks the car for them. The rule (revisor): the car's own sensor goes before any
// forecast, a forecast is for later or elsewhere; only what is read stands in the line, with no value, no place and
// nobody's seat; of what is not read she says she does not know, never "no".

const carNote = "car" // her context's key for the line

// the occurrences, in the line's order, by her world's class,sphere
var carReadGoing = []struct{ key, words string }{
	{"rain,outside", "It is raining outside."},
	{"airing,here", "A window is open."},
}

// the levels read, by quality,sphere and level (fair says nothing)
var carReadLevels = []struct{ key, level, words string }{
	{"temperature,outside", readings.Low, "It is cold outside."},
	{"temperature,outside", readings.High, "It is hot outside."},
}

const carRule = "A reading of the car's own sensors is of here and now and goes before any forecast; a forecast is " +
	"for later or elsewhere. Of rain, the windows, the cold outside and whether the car moves, what is not read here " +
	"you do not know: say so, never no."

// carLine: the line for what is read; the rule alone when nothing is.
func carLine(going []string, levels map[string]string, car string) string {
	var said []string
	for _, g := range carReadGoing {
		for _, k := range going {
			if k == g.key {
				said = append(said, g.words)
			}
		}
	}
	for _, l := range carReadLevels {
		if levels[l.key] == l.level {
			said = append(said, l.words)
		}
	}
	if car == carstate.Driving {
		said = append(said, "The car is moving.")
	}
	if len(said) == 0 {
		return "The car's own sensors read nothing of this now. " + carRule
	}
	return "The car's own sensors say, now: " + strings.Join(said, " ") + " " + carRule
}

// carSays: the line kept in her context, told again only when it changes.
type carSays struct {
	sensed func() ([]string, map[string]string) // her world's (cabinworld.Domain.Sensed); nil returns: nothing read
	car    func() string                        // the car's state (carstate)
	know   func(line string)

	mu   sync.Mutex
	last string
}

func (c *carSays) beat() {
	var going []string
	var levels map[string]string
	if c.sensed != nil {
		going, levels = c.sensed()
	}
	line := carLine(going, levels, c.car())
	c.mu.Lock()
	changed := line != c.last
	c.last = line
	c.mu.Unlock()
	if changed {
		c.know(line)
	}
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
