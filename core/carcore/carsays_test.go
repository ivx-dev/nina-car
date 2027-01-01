package carcore

import (
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// What the car's sensors read is in her model's context as plain sentences, before any forecast, and only what is read:
// rain, an open window, the cold outside, the car moving (revisor, 1 Jan 2027: she said "it isn't raining" while the
// car read rain). CONTROL: with nothing read the line says none of them, and tells her she does not know.
func TestHerContextHasWhatTheCarReads(t *testing.T) {
	var lines []string
	read := func(going []string, levels map[string]string) *carSays {
		return &carSays{car: func() string { return carstate.Driving }, know: func(l string) { lines = append(lines, l) },
			sensed: func() ([]string, map[string]string) { return going, levels }}
	}
	c := read([]string{"airing,here", "blowing,here", "rain,outside"}, map[string]string{"temperature,outside": readings.Low, "temperature,here": readings.Low})
	c.beat()
	c.beat() // the same: not told again
	if len(lines) != 1 {
		t.Fatalf("told %d times: %q", len(lines), lines)
	}
	l := lines[0]
	for _, want := range []string{"It is raining outside.", "A window is open.", "It is cold outside.", "The car is moving.", "before any forecast", "never no"} {
		if !strings.Contains(l, want) {
			t.Errorf("no %q in %q", want, l)
		}
	}
	if strings.Index(l, "raining") > strings.Index(l, "forecast") {
		t.Errorf("the reading is not before the rule about a forecast: %q", l)
	}
	for _, not := range []string{"°", "%", "km/h", "Row", "Driver", "Passenger", "blowing"} { // no value, no seat, only these four
		if strings.Contains(l, not) {
			t.Errorf("%q in %q", not, l)
		}
	}

	lines = nil
	c = read(nil, map[string]string{"temperature,outside": readings.Fair})
	c.car = func() string { return carstate.Parked }
	c.beat()
	l = lines[0]
	for _, not := range []string{"raining", "window is open", "cold outside.", "hot outside.", "is moving"} {
		if strings.Contains(l, not) {
			t.Errorf("nothing read, and %q in %q", not, l)
		}
	}
	if !strings.Contains(l, "you do not know") {
		t.Errorf("nothing read, and she is not told she does not know: %q", l)
	}
	c.sensed = nil // her world not made yet
	c.beat()
	if len(lines) != 1 {
		t.Errorf("the same line told again: %q", lines)
	}
}
