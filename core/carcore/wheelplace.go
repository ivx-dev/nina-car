package carcore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	"gopkg.in/yaml.v3"
)

// Where a spoken turn came from: the wheel's place, or elsewhere. Her rules give a pace, a lane and a way of the
// driving to the person at the wheel alone, and a voice whose place is not known is never taken for theirs (nina-core
// core/whospeaks.go). Nothing here says who anybody is: no name and no role is read from an angle.
//
// THE BOUNDARY WITH THE VOICE SERVICE: her dialogue's "turn" event may carry angleField, a number: the direction the
// whole utterance came from, in degrees, as the microphone array counts them (any turn of 360 is the same). ABSENT when
// it is not known, for a typed line, for a note, and for a turn joined from utterances that came from different
// directions. Without it every turn is of unknown place, as it is with no cabin.wheel_sector. Who says it: the car's audio
// service, asked at an utterance's end (voicefrom; Open).
//
// The angle ends here: it is turned into one of three words for her gate. Her dialogue gives it to SubscribePrivate alone,
// which followTurns has: not to its writers, nor to its other subscribers (her panel and her screens). noAngles is a
// second guard before every line of her events' file and her process's log.
const angleField = dialogue.FromField

// wheelSector: the angles that are the wheel's place, from..to as the degrees grow, both counted in (330..30 goes
// through 0). The zero value: no table.
type wheelSector struct {
	from, to float64
	set      bool
}

// carWheel: cabin.wheel_sector of her dialogue's config (the dialogue itself reads no such key). One that is no two
// different angles is an error, and no table.
func carWheel(path string) (wheelSector, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return wheelSector{}, err
	}
	var part struct {
		Cabin struct {
			Wheel yaml.Node `yaml:"wheel_sector"`
		} `yaml:"cabin"`
	}
	if err := yaml.Unmarshal(b, &part); err != nil {
		return wheelSector{}, fmt.Errorf("cabin: not read")
	}
	if part.Cabin.Wheel.IsZero() || part.Cabin.Wheel.Tag == "!!null" {
		return wheelSector{}, nil
	}
	var at []float64
	if err := part.Cabin.Wheel.Decode(&at); err != nil || len(at) != 2 || !finite(at[0]) || !finite(at[1]) {
		return wheelSector{}, fmt.Errorf("cabin.wheel_sector: not two angles in degrees, [from, to]")
	}
	s := wheelSector{from: turnOf(at[0]), to: turnOf(at[1]), set: true}
	if s.from == s.to {
		return wheelSector{}, fmt.Errorf("cabin.wheel_sector: from and to are one direction")
	}
	return s, nil
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// turnOf: the angle within one turn, 0 and more, less than 360.
func turnOf(deg float64) float64 {
	if deg = math.Mod(deg, 360); deg < 0 {
		deg += 360
	}
	return deg
}

// place: one of dialoguegate's three words for an event's angle.
func (s wheelSector) place(angle any) string {
	var deg float64
	switch x := angle.(type) {
	case float64:
		deg = x
	case float32:
		deg = float64(x)
	case int:
		deg = float64(x)
	case int64:
		deg = float64(x)
	default:
		return dialoguegate.FromUnknown
	}
	if !s.set || !finite(deg) {
		return dialoguegate.FromUnknown
	}
	deg = turnOf(deg)
	in := deg >= s.from && deg <= s.to
	if s.from > s.to {
		in = deg >= s.from || deg <= s.to
	}
	if in {
		return dialoguegate.FromWheel
	}
	return dialoguegate.FromElsewhere
}

// placed: the event as her gate is given it: the angle gone, and a turn with its word. The event is every
// subscriber's: a copy is changed.
func (s wheelSector) placed(e map[string]any) map[string]any {
	_, angled := e[angleField]
	turn := e["ev"] == "turn"
	if !angled && !turn {
		return e
	}
	out := maps.Clone(e)
	delete(out, angleField)
	if turn { // said here and nowhere else
		out["from"] = s.place(e[angleField])
	}
	return out
}

// noAngles: w, with no angle in any line of her dialogue's events (one JSON object a line). A line that has one and
// cannot be read is not written.
func noAngles(w io.Writer) io.Writer { return angleless{w} }

type angleless struct{ w io.Writer }

func (a angleless) Write(line []byte) (int, error) {
	if !bytes.Contains(line, []byte(angleField)) {
		return a.w.Write(line)
	}
	var d map[string]json.RawMessage
	if json.Unmarshal(line, &d) != nil {
		return len(line), nil
	}
	if _, has := d[angleField]; !has { // the word alone, in a text
		return a.w.Write(line)
	}
	delete(d, angleField)
	b, err := json.Marshal(d)
	if err != nil {
		return len(line), nil
	}
	if _, err := a.w.Write(append(b, '\n')); err != nil {
		return 0, err
	}
	return len(line), nil
}
