package carcore

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	hf "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/heard_from"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// The deployment's table: which directions are the wheel's place, both its angles counted in, through 0 too, any turn
// of 360 the same. With no table, or no angle, or what is no number, the place is not known.
func TestWhichDirectionsAreTheWheelsPlace(t *testing.T) {
	const w, e, u = dialoguegate.FromWheel, dialoguegate.FromElsewhere, dialoguegate.FromUnknown
	for _, c := range []struct {
		table string
		angle any
		want  string
	}{
		{"[300, 350]", 320.0, w}, {"[300, 350]", 300, w}, {"[300, 350]", int64(350), w}, {"[300, 350]", -40.0, w}, {"[300, 350]", 680.0, w},
		{"[300, 350]", 299.9, e}, {"[300, 350]", 0.0, e}, {"[300, 350]", 40.0, e},
		{"[330, 30]", 0.0, w}, {"[330, 30]", 359.0, w}, {"[330, 30]", 30.0, w}, {"[330, 30]", 31.0, e}, {"[330, 30]", 180.0, e},
		{"[-30, 30]", 345.0, w}, {"[-30, 30]", 90.0, e},
		{"[300, 350]", nil, u}, {"[300, 350]", "320", u}, {"[300, 350]", math.NaN(), u}, {"[300, 350]", math.Inf(1), u},
		{"", 320.0, u}, {"", nil, u},
	} {
		s, err := carWheel(wheelConfig(t, c.table))
		if err != nil {
			t.Fatalf("%s: %v", c.table, err)
		}
		if got := s.place(c.angle); got != c.want {
			t.Errorf("%s, a voice from %v: %s, want %s", c.table, c.angle, got, c.want)
		}
	}
	for _, bad := range []string{"front", "[300]", "[1, 2, 3]", "[a, b]", "[20, 20]", "[0, 360]", "[.nan, 3]", "{from: 1, to: 2}"} {
		s, err := carWheel(wheelConfig(t, bad))
		if err == nil || s.place(320.0) != u {
			t.Errorf("%s was taken for a table: %+v %v", bad, s, err)
		}
	}
}

func wheelConfig(t *testing.T, table string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "dialogue.yaml")
	text := "key: none\n"
	if table != "" {
		text += "cabin:\n  wheel_sector: " + table + "\n"
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// An event is every subscriber's: her gate's copy has the word and no angle, the event itself is as it was. A word that
// came with the event is not taken; what is no turn gets none.
func TestHerGatesCopyOfATurnHasTheWordAndNoAngle(t *testing.T) {
	s := wheelSector{from: 300, to: 350, set: true}
	e := map[string]any{"ev": "turn", "text": "Go slower.", angleField: 320.0, "from": "elsewhere"}
	got := s.placed(e)
	if _, has := got[angleField]; has || got["from"] != dialoguegate.FromWheel || e[angleField] != 320.0 || e["from"] != "elsewhere" {
		t.Errorf("her gate's %v, the event %v", got, e)
	}
	if got := s.placed(map[string]any{"ev": "turn", "text": "typed", "from": "wheel"}); got["from"] != dialoguegate.FromUnknown {
		t.Errorf("a turn with no angle: %v", got)
	}
	if got := s.placed(map[string]any{"ev": "heard", angleField: 320.0}); len(got) != 1 {
		t.Errorf("no turn: %v", got)
	}
}

// inHerCar: her core opened in a home of its own, with her rules (rules) and the table in her config.
func inHerCar(t *testing.T, rules []string, table string, logValues bool, events *strings.Builder) (*Car, string) {
	t.Helper()
	home := startHome(t)
	b, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if table != "" {
		b = append(b, "\ncabin:\n  wheel_sector: "+table+"\n"...)
	}
	if err := os.WriteFile(ConfigPath(home), b, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	o := Options{Home: home, Grpc: "unix:" + socket(t), Rules: rules, LogValues: logValues}
	if events != nil {
		o.Events = events
	}
	c, err := Open(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Log.Close(); c.out.Close() })
	return c, home
}

// THE ANGLE IS IN NO LOG, nor is what was made of it: not in her events' file, in a car and on a test unit that writes
// the whole dialogue, not for whoever is given her events, not in her log. CONTROL: the turn itself is there.
func TestWhereAVoiceCameFromIsInNoLog(t *testing.T) {
	for _, values := range []bool{false, true} {
		var given strings.Builder
		c, home := inHerCar(t, nil, "[300, 350]", values, &given)
		turns, done := c.D.SubscribePrivate()
		screens, off := c.D.Ev.Subscribe()
		defer off()
		defer done()
		c.D.Ev.Ev("turn", map[string]any{"turn": 7, "text": "Go slower.", angleField: 321.5})
		heard := map[string]any{}
		for heard["ev"] != "turn" {
			heard = <-turns
		}
		if heard[angleField] != 321.5 {
			t.Fatalf("CONTROL: her dialogue's own event: %v", heard)
		}
		shown := map[string]any{}
		for shown["ev"] != "turn" {
			shown = <-screens
		}
		if _, has := shown[angleField]; has || shown["text"] != "Go slower." {
			t.Errorf("her screens' event: %v", shown)
		}
		c.hears(heard)
		call := c.gate.G.Wrap("slower", func(ctx context.Context, _ map[string]any) map[string]any {
			return map[string]any{"status": "refused", "text": "no", "from": dialoguegate.From(ctx)}
		})
		if got := call(context.Background(), map[string]any{"act": "request", "evidence": "Go slower"}); got["from"] != dialoguegate.FromWheel {
			t.Fatalf("CONTROL: the call came from %v", got)
		}
		c.Log.Close()
		file, err := os.ReadFile(EventsPath(home))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(file), `"turn":7`) || !strings.Contains(given.String(), `"turn":7`) {
			t.Fatalf("CONTROL: the turn is not written: %s / %s", file, given.String())
		}
		all := map[string]string{"her events' file": string(file), "her events' reader": given.String()}
		for _, f := range []string{"log.db", "log.db-wal"} {
			b, err := os.ReadFile(filepath.Join(home, ".local", "share", "nina-car", f))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			all[f] = string(b)
		}
		for where, text := range all {
			for _, no := range []string{"321.5", angleField, `"from":"wheel"`, "asker_drives"} {
				if strings.Contains(text, no) {
					t.Errorf("values %v: %s has %s", values, where, no)
				}
			}
		}
	}
}

// The second guard: a line that came with an angle all the same is written without it; one that cannot be read is not
// written; the word in somebody's text is a text.
func TestALineWithAnAngleIsWrittenWithoutIt(t *testing.T) {
	for line, want := range map[string]string{
		`{"ev":"turn","from_deg":321.5,"text":"Go slower."}` + "\n": `{"ev":"turn","text":"Go slower."}` + "\n",
		`{"ev":"turn","text":"what is from_deg?"}` + "\n":           `{"ev":"turn","text":"what is from_deg?"}` + "\n",
		`{"ev":"turn","from_deg":321.5,`:                            "",
		`{"ev":"turn","text":"Go slower."}` + "\n":                  `{"ev":"turn","text":"Go slower."}` + "\n",
	} {
		var out strings.Builder
		if n, err := noAngles(&out).Write([]byte(line)); err != nil || n != len(line) || out.String() != want {
			t.Errorf("%q is written %q (%d %v)", line, out.String(), n, err)
		}
	}
}

// everyRow: all her log has, of every stream, as it stands there.
func everyRow(t *testing.T, home string) []string {
	t.Helper()
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var out []string
	if err := L.Read(context.Background(), 0, func(e nlog.Event) error {
		out = append(out, fmt.Sprintf("%s %s", e.Kind, e.Data))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// WITH A TABLE OF THE WHEEL'S PLACE her dialogue asks the car's audio service where a voice came from; her log has that
// it answers, and no direction. CONTROL: with no table nobody is asked, and her dialogue knows of no direction.
func TestWithATableTheAudioServiceIsAsked(t *testing.T) {
	was := askVoice
	defer func() { askVoice = was }()
	asked := 0
	askVoice = func() func(context.Context, uint64, uint64) (*hf.HeardAnswer, error) {
		return func(_ context.Context, begins, ends uint64) (*hf.HeardAnswer, error) {
			asked++
			r := func(before, deg uint32) *hf.HeardReading { return &hf.HeardReading{BeforeMs: before, Degrees: deg} }
			return &hf.HeardAnswer{Readings: []*hf.HeardReading{r(700, 317), r(450, 319), r(200, 318)}}, nil
		}
	}
	plain, _ := inHerCar(t, nil, "", true, nil)
	if plain.D.Direction != nil {
		t.Error("CONTROL: no table, and the dialogue has somebody to ask")
	}
	c, home := inHerCar(t, nil, "[300, 350]", true, nil)
	if c.D.Direction == nil {
		t.Fatal("a table, and nobody to ask")
	}
	for range 2 {
		deg, ok := c.D.Direction(context.Background(), time.Now().Add(-time.Second), time.Now())
		if !ok || c.wheel.place(deg) != dialoguegate.FromWheel {
			t.Errorf("a voice from %v %v", deg, ok)
		}
	}
	c.Log.Close()
	if r := rows(t, home, "sys", "voice_from"); asked != 2 || len(r) != 1 || !strings.Contains(r[0], `"answers":true`) || !strings.Contains(r[0], `"stand_in":false`) {
		t.Errorf("asked %d times, her log: %v", asked, r)
	}
	all := strings.Join(everyRow(t, home), "\n")
	if !strings.Contains(all, "voice_from") {
		t.Fatal("CONTROL: the row is not among all rows")
	}
	for _, no := range []string{"317", "318", "319", "320"} {
		if regexp.MustCompile(`[^0-9.]` + no + `(\.0*)?[^0-9]`).MatchString(all) {
			t.Errorf("her log has %s", no)
		}
	}
}

// A table that is none keeps her from nothing: she starts, every place is unknown, and her log says why, once.
func TestATableThatIsNoneIsSaidAndSheStarts(t *testing.T) {
	c, home := inHerCar(t, nil, "front", false, nil)
	if got := c.wheel.place(320.0); got != dialoguegate.FromUnknown {
		t.Errorf("a voice is from %s", got)
	}
	c.Log.Close()
	if r := rows(t, home, "sys", "wheel_sector"); len(r) != 1 || !strings.Contains(r[0], "not two angles") {
		t.Errorf("her log: %v", r)
	}
}

// FROM THE VOICE'S DIRECTION TO HER RULES, on the image the car ships: the driver's wish of the driving is passed on,
// a rider's is not, nor one whose place is not known (no angle, or no table). The turn comes as her dialogue tells it,
// the call as her voice makes it.
func TestAWishOfTheDrivingIsTakenFromTheWheelAlone(t *testing.T) {
	plugin := shipped(t, true)
	for _, c := range []struct {
		name, table string
		angle       any
		passed      bool
	}{
		{"the wheel", "[300, 350]", 320.0, true},
		{"elsewhere", "[300, 350]", 40.0, false},
		{"no angle", "[300, 350]", nil, false},
		{"no table", "", 320.0, false},
	} {
		car, _ := inHerCar(t, []string{plugin}, c.table, false, nil)
		var out []string
		var err error
		wish := car.gate.G.Wrap("wish", func(ctx context.Context, _ map[string]any) map[string]any {
			out, err = car.K.TellAsked(ctx, "driving_wish(lower,driving_pace)", "helm(assisted)")
			return map[string]any{"status": "done", "text": "told"}
		})
		e := map[string]any{"ev": "turn", "turn": 1, "text": "Go slower."}
		if c.angle != nil {
			e[angleField] = c.angle
		}
		events := make(chan map[string]any, 1)
		events <- e
		close(events)
		followTurns(context.Background(), events, car.hears, car.gate.G.Spend,
			func(string, string, func()) (bool, string) { return false, "" }, func(string, string) {})
		if r := wish(context.Background(), map[string]any{"act": "request", "evidence": "Go slower"}); r["status"] != "done" || err != nil {
			t.Fatalf("%s: %v %v", c.name, r, err)
		}
		passed, left := slices.Contains(out, "pass_on(lower,driving_pace)"), slices.Contains(out, "for_the_driver(lower,driving_pace)")
		if passed != c.passed || left == c.passed {
			t.Errorf("%s: passed on %v, left for the driver %v: %s", c.name, passed, left, fmt.Sprint(out))
		}
	}
}
