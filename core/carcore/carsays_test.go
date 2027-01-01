package carcore

import (
	"os"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// What is heard of the car is in her model's context as plain sentences, before the rule about a forecast: so, or not
// so (revisor, 1 Jan 2027: she said "it isn't raining" while the car heard rain; and dry must stay "no", not "I don't
// know"). The car moving or standing. The windows only as a plus, never in the do-not-know sentence (Cabin's line is the
// word on them). No value, no seat.
func TestHerContextHasWhatIsHeardOfTheCar(t *testing.T) {
	var lines []string
	say := func(going map[string]bool, levels map[string]string, car string) string {
		lines = nil
		c := &carSays{car: func() string { return car }, know: func(l string) { lines = append(lines, l) },
			heard: func() (map[string]bool, map[string]string) { return going, levels }}
		c.beat()
		c.beat() // told again: a context line is for the next turn alone, and a new conversation drops it
		if len(lines) != 2 || lines[0] != lines[1] {
			t.Fatalf("not told at each beat: %q", lines)
		}
		return lines[0]
	}
	has := func(l string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(l, w) {
				t.Errorf("no %q in %q", w, l)
			}
		}
	}
	hasNot := func(l string, not ...string) {
		t.Helper()
		for _, n := range not {
			if strings.Contains(l, n) {
				t.Errorf("%q in %q", n, l)
			}
		}
	}

	l := say(map[string]bool{"rain,outside": true, "airing,here": true, "blowing,here": true}, map[string]string{"temperature,outside": readings.Low}, carstate.Driving)
	has(l, "It is raining outside.", "A window is open.", "It is cold outside.", "The car is moving.", "before any forecast")
	if strings.Index(l, "raining") > strings.Index(l, "forecast") {
		t.Errorf("the reading is not before the rule: %q", l)
	}
	hasNot(l, "°", "%", "km/h", "Row", "Driver", "Passenger", "blowing")

	l = say(map[string]bool{"rain,outside": false}, map[string]string{"temperature,outside": readings.Fair}, carstate.Parked) // dry, heard
	has(l, "It is not raining outside.", "It is not cold outside.", "The car is standing.")
	hasNot(l, "It is raining", "window", "not known")

	l = say(nil, nil, carstate.Parked) // nothing heard: the start without the address, or the link lost
	has(l, "The car is standing.", rainUnknown, coldUnknown)
	hasNot(l, "raining outside.", "It is cold outside.", "window is open")

	l = say(map[string]bool{"airing,here": false}, nil, carstate.StateUnknown) // all four windows heard shut; state unknown
	has(l, "No window is open.")
	hasNot(l, "moving", "standing")
	hasNot(l, "window is not known", "windows is not known")
	if strings.Contains(carRule, "window") || strings.Contains(carRule, "not known") {
		t.Errorf("the rule names the windows, or what is not known: %q", carRule)
	}
}

// A car that is not a real one says so at the end of the line, in every turn, with no tool called (revisor, 1 Jan 2027:
// asked "is this a real car?" she said yes). By the image's word, as the plugins: IVX_VEHICLE_KIND "vehicle" alone is a
// real car; missing, empty or any other word is a made-up one. CONTROL: with "vehicle", nothing of it.
func TestAMadeUpCarIsSaidAfterTheReadings(t *testing.T) {
	for _, kind := range []string{"", "simulated", "Vehicle", "vehicles", "stand-in"} {
		t.Setenv("IVX_VEHICLE_KIND", kind)
		if !madeUpCar() {
			t.Errorf("IVX_VEHICLE_KIND %q: taken for a real car", kind)
		}
	}
	os.Unsetenv("IVX_VEHICLE_KIND")
	if !madeUpCar() {
		t.Error("IVX_VEHICLE_KIND missing: taken for a real car")
	}
	t.Setenv("IVX_VEHICLE_KIND", "vehicle")
	if madeUpCar() {
		t.Error(`IVX_VEHICLE_KIND "vehicle": taken for a made-up car`)
	}

	going := map[string]bool{"rain,outside": true}
	made := carLine(going, nil, carstate.Driving, true)
	if !strings.HasSuffix(made, madeUpWords) || strings.Index(made, "It is raining outside.") > strings.Index(made, madeUpWords) {
		t.Errorf("a made-up car: the readings not before the sentence, or no sentence: %q", made)
	}
	if real := carLine(going, nil, carstate.Driving, false); strings.Contains(real, "made-up") || strings.Contains(real, "made up") {
		t.Errorf("a real car, and the line says made up: %q", real)
	}
}
