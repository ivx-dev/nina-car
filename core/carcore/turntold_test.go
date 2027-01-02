package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/dialoguegate"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

const shut = "closed"

// says: her voice's tool, called from FROM; asked again while her rules are busy with her start.
func (cb *cabinRun) says(from string, args map[string]any) (status, text string) {
	cb.t.Helper()
	status, text = cb.c.turn.told(dialoguegate.WithFrom(context.Background(), from), args)
	cb.t.Logf("%s %v -> %s: %s", from, args, status, text)
	return status, text
}

func stands(class, sphere, as string) map[string]any {
	return map[string]any{"what": "stands_said", "class": class, "sphere": sphere, "stands": as}
}

// notes: what she is to say on her own, taken where it leaves her rules' part.
func (cb *cabinRun) notes() func(wait time.Duration) []string {
	got := make(chan string, 64)
	cb.c.turn.note = func(level, key, text string) { got <- level + ": " + text }
	cb.c.turn.question = func(key, text string) { got <- "question: " + text }
	return func(wait time.Duration) (out []string) {
		for end := time.After(wait); ; {
			select {
			case s := <-got:
				out = append(out, s)
			case <-end:
				return out
			}
		}
	}
}

// quiet: nothing is owed by her rules any more, so that the next turn's answer is its own.
func (cb *cabinRun) quiet() {
	cb.t.Helper()
	cb.asks(dialoguegate.FromUnknown, "word_due(talk)")
}

// WHAT SOMEBODY SAYS OF A DOOR IS WEIGHED BY HER RULES, by who says it: the driver is believed over the reading, a
// passenger is not and the driver is asked; she answers in her rules' sentence, with the words of this car. CONTROLS: a
// word that agrees needs no answer; a thing this car has not, and a word that is none of the contract's, tell nothing.
func TestWhatIsSaidOfADoorIsWeighedByWhoSaysIt(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		cb.parked("PARKED", "parked")
		cb.all(frontDoors, "IsOpen", false)
		cb.all(rearDoors, "IsOpen", true)
		cb.quiet()
		for _, c := range []struct {
			name, from string
			args       map[string]any
			status     string
			want       []string // parts of the answer; none: her rules conclude nothing
		}{
			{"the driver, as it is read", dialoguegate.FromWheel, stands("door", "here", shut), "done", nil},
			{"a passenger, against the reading", dialoguegate.FromElsewhere, stands("door", "beside", shut), "done", []string{"door", "I ask the driver"}},
			{"the driver, against the reading", dialoguegate.FromWheel, stands("door", "beside", shut), "done", []string{"as the driver says", "door"}},
			{"a flap where no flap is", dialoguegate.FromWheel, stands("closure", "here", shut), "refused", []string{"no such thing"}},
			{"no word of the contract", dialoguegate.FromWheel, stands("door", "here", "stands_unknown"), "refused", []string{"`stands` is one of"}},
			{"no port of the contract", dialoguegate.FromWheel, map[string]any{"what": "door"}, "refused", []string{"`what` is one of"}},
		} {
			status, text := cb.says(c.from, c.args)
			if status != c.status || c.want == nil && text != turnNothing || strings.ContainsAny(text, "{}") && c.status == "done" {
				t.Errorf("%s: %s %q", c.name, status, text)
			}
			for _, w := range c.want {
				if !strings.Contains(text, w) {
					t.Errorf("%s: %q, want %q in it", c.name, text, w)
				}
			}
		}
		// whether the car fits: nothing measures it, and she says that she cannot confirm it
		if _, text := cb.says(dialoguegate.FromUnknown, map[string]any{"what": "fit_question", "class": "place"}); !strings.Contains(text, "cannot confirm") {
			t.Errorf("does it fit: %q", text)
		}
		for _, x := range rows(t, cb.home, "sys", "turn_told") {
			if strings.Contains(x, "door") || strings.Contains(x, "driver") {
				t.Errorf("her log says who said what of which thing: %s", x)
			}
		}
	})
}

// A DANGER HER RULES CONCLUDE WHEN NOBODY ASKED IS SAID AT ONCE; the question to the driver waits for a calm road and is
// put when it is calm. CONTROL: the door read shut, the same drive brings no word.
func TestWhatIsConcludedOutsideATurnIsSaidWhenItsWeightMay(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		notes := cb.notes()
		calm(cb, true)
		cb.parked("PARKED", "parked")
		cb.all(rearDoors, "IsOpen", true)
		cb.quiet()
		if _, text := cb.says(dialoguegate.FromWheel, stands("door", "beside", shut)); !strings.Contains(text, "as the driver says") {
			t.Fatalf("the driver: %q", text)
		}
		if got := notes(time.Second); len(got) != 0 {
			t.Errorf("parked: %q", got)
		}
		cb.parked("DRIVING", "driving") // her core tells her rules that the car moved
		if got := notes(6 * time.Second); len(got) != 1 || !strings.HasPrefix(got[0], "urgent: ") || !strings.Contains(got[0], "door") {
			t.Errorf("driving, the door still read open: %q, want one grave word", got)
		}
		cb.all(rearDoors, "IsOpen", false)
		cb.parked("PARKED", "parked")
		cb.parked("DRIVING", "driving")
		if got := notes(3 * time.Second); len(got) != 0 {
			t.Errorf("CONTROL: read shut: %q", got)
		}
	})
}

// A PASSENGER SAYS THE DOOR IS AJAR WHILE THE CAR READS IT SHUT AND DRIVES: it is said at once on a busy road, as what it
// is, who says so and how the car reads it; once, and no question comes after it when the road is calm. CONTROLS: in a
// parked car the driver is asked; a window down is no danger, and is asked about.
func TestAPassengersWordOfADangerIsSaidAtOnceAsTheirs(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		notes := cb.notes()
		calm(cb, true)
		cb.parked("PARKED", "parked")
		cb.all(frontDoors, "IsOpen", false)
		cb.all(rearDoors, "IsOpen", false)
		cb.quiet()
		if _, text := cb.says(dialoguegate.FromElsewhere, stands("door", "here", "ajar")); !strings.Contains(text, "I ask the driver") || strings.Contains(text, "passenger says") {
			t.Errorf("CONTROL: parked: %q", text)
		}
		notes(time.Second)
		cb.parked("DRIVING", "driving")
		calm(cb, false)
		_, text := cb.says(dialoguegate.FromElsewhere, stands("door", "beside", "ajar"))
		if !strings.Contains(text, "Your passenger says") || !strings.Contains(text, "the car reads it") || strings.Contains(text, "ask the driver") {
			t.Errorf("driving, a busy road: %q", text)
		}
		if _, text := cb.says(dialoguegate.FromElsewhere, stands("door", "beside", "ajar")); text != turnNothing {
			t.Errorf("said again: %q, want nothing new", text)
		}
		calm(cb, true)
		cb.quiet()
		for _, n := range notes(3 * time.Second) {
			if strings.Contains(n, "door") {
				t.Errorf("after it: %q", n)
			}
		}
	})
}

func calm(cb *cabinRun, is bool) {
	for _, p := range []string{"Vehicle.Body.Lights.DirectionIndicator.Left.IsSignaling", "Vehicle.Body.Lights.DirectionIndicator.Right.IsSignaling",
		"Vehicle.ADAS.EBA.IsEngaged", "Vehicle.ADAS.ESC.IsEngaged"} {
		cb.put(p, false)
	}
	cb.put("Vehicle.Body.Windshield.Front.Wiping.Mode", "SLOW")
	cb.put("Vehicle.ADAS.ABS.IsEngaged", !is)
}

// WHAT WAITS IS SAID ONCE ITS WEIGHT IS LET GO, and a word about one weight lets no other go. A test's own rules.
func TestAWordWaitsForItsOwnWeight(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		own := newTurnTold(cb.c.turn.set)
		own.log = func(string, map[string]any) {}
		var told, said, back []string
		own.due = func(atoms ...string) ([]string, error) { told = append(told, atoms...); return nil, nil }
		own.note = func(level, _, text string) { said = append(said, level) }
		own.question = func(_, text string) { said = append(said, "question") }
		own.back = func(a string) { back = append(back, a) }
		own.concluded([]string{"unsure_of(door,here,ajar,closed)"}, "Is it ajar or closed?")
		own.concluded([]string{"fit_says(place,both_fit)", "act"}, "It fits.")
		own.concluded([]string{"fit_says(place,both_fit)"}, "") // nothing to say it with
		own.beat()
		if fmt.Sprint(told) != "[word_due(question) word_due(talk)]" || len(said) != 0 {
			t.Errorf("told %v, said %v", told, said)
		}
		own.concluded([]string{"word_goes(grave)"}, "")
		own.beat()
		if len(said) != 0 {
			t.Errorf("a grave word let go: %v", said)
		}
		own.concluded([]string{"word_back(question)"}, "")
		own.beat()
		own.concluded([]string{"word_goes(talk)"}, "")
		own.beat()
		if fmt.Sprint(said, back) != "[question important] [word_back(question)]" {
			t.Errorf("said %v, given back %v", said, back)
		}
	})
}

// HER VOICE'S TOOL IS THE CONTRACT'S: every port, every key's words, and the gate's arguments for a call of the turn;
// what was said to somebody else is not taken, a remark is, with the place it came from.
func TestTheToolOfWhatIsSaidIsTheContracts(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		tool := cb.c.turn.tool()
		for _, p := range cb.c.turn.c.Ports {
			if !strings.Contains(tool.Description, p.Means) {
				t.Errorf("%s is not told of", p.Name)
			}
		}
		b, _ := json.Marshal(tool.Parameters)
		for _, w := range []string{`"cable_lock"`, `"braking"`, `"ajar"`, `"fault_left"`} {
			if !strings.Contains(string(b), w) {
				t.Errorf("%s is no choice: %s", w, b)
			}
		}
		if !slices.ContainsFunc(cb.c.own, func(o port.VoiceTool) bool { return o.Name == tool.Name }) {
			t.Error("her voice has no such tool")
		}
		var from []string
		tool.Call = func(ctx context.Context, args map[string]any) (string, string) {
			from = append(from, dialoguegate.From(ctx))
			return "done", "told"
		}
		g := port.NewGate(func(string, string, any) {}, nil)
		params, call := g.Tool(tool)
		if req := fmt.Sprint(params["required"]); !strings.Contains(req, "act") || !strings.Contains(req, "evidence") {
			t.Errorf("the gate does not ask what the turn was: %s", req)
		}
		g.Observe(map[string]any{"ev": "turn", "text": "the door is shut", "from": dialoguegate.FromWheel, "turn": "t1"})
		args := func(to, said string) map[string]any {
			a := stands("door", "here", shut)
			a["act"], a["evidence"], a[dialoguegate.SaidTo] = "statement", said, to
			return a
		}
		ctx := context.Background()
		if r := call(ctx, args(dialoguegate.AddressedOther, "the door is shut")); r["status"] == "done" {
			t.Errorf("said to somebody else: %v", r)
		}
		if r := call(ctx, args(dialoguegate.Addressees[0], "the trunk is open")); r["status"] == "done" {
			t.Errorf("never said: %v", r)
		}
		if r := call(ctx, args(dialoguegate.Addressees[0], "the door is shut")); r["status"] != "done" || len(from) != 1 || from[0] != dialoguegate.FromWheel {
			t.Errorf("said to her: %v, from %v", r, from)
		}
	})
}
