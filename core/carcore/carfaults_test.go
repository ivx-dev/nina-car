package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
	"github.com/nina-ai-dev/nina-core/dialoguegate"

	"github.com/nina-ai-dev/nina-car/core/carcore/director"
	"github.com/nina-ai-dev/nina-car/core/carcore/faults"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// carfaults_test.go: what the car reports as wrong, through her real rules: nina-narratives' car (R) built here with
// metisc (METISC), in the shape its personality is installed in, with the contract beside it; without R, the pinned
// personality as it is installed. The plugin's state is a
// stand-in's and so are its words; the clock is the test's.

// faultRules: her car's rules as R has them, as an installed personality; and the car's director is theirs for this test.
func faultRules(t *testing.T) string {
	t.Helper()
	R, metisc := os.Getenv("R"), os.Getenv("METISC")
	if R == "" || metisc == "" {
		return shipped(t, true) // it has them since its image 850608faefeb
	}
	if _, err := os.Stat(filepath.Join(R, faults.Source)); err != nil {
		t.Skipf("R has no contract of the car's faults: %v", err)
	}
	d := shipped(t, true)
	run := func(dir, name string, args ...string) {
		t.Helper()
		c := exec.Command(name, args...)
		c.Dir, c.Env = dir, append(os.Environ(), "METIS_HOME="+dir)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	domains := filepath.Join(d, "domains")
	if err := os.RemoveAll(domains); err != nil {
		t.Fatal(err)
	}
	run(d, "cp", "-rL", filepath.Join(R, "workspaces", "car", "domains"), domains)
	if err := os.RemoveAll(filepath.Join(domains, "build")); err != nil { // a build of somebody's in R
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(R, "ontology"), filepath.Join(domains, "ontology")); err != nil {
		t.Fatal(err)
	}
	// (the compiler goes deep on a whole car: eight megabytes of stack are not enough for every state of her rules)
	run(domains, "sh", "-c", `ulimit -S -s "$(ulimit -H -s)"; exec "$0" build .`, metisc)
	if err := os.Remove(filepath.Join(domains, "ontology")); err != nil {
		t.Fatal(err)
	}
	for to, from := range map[string]string{"ontology/port/her.rows": "ontology/port/her.rows", "ontology/" + readings.File: "ontology/" + readings.File, faults.File: faults.Source} {
		b, err := os.ReadFile(filepath.Join(R, from))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(domains, to)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	img, _ := filepath.Glob(filepath.Join(domains, "build", "car.image.v-*"))
	if len(img) != 1 {
		t.Fatalf("images: %v", img)
	}
	// its golden is this compiler's build of it, whichever R's own was made with
	if err := os.WriteFile(filepath.Join(domains, "image.golden"), []byte(img[0][strings.LastIndex(img[0], "v-")+2:]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := director.Generate(R, img[0], "test")
	if err != nil {
		t.Fatal(err)
	}
	was := carDirector
	carDirector = func() (director.Expect, error) { return e, nil }
	t.Cleanup(func() { carDirector = was })
	return d
}

// faultsRun: her car on those rules, with a stand-in for the plugin.
type faultsRun struct {
	t    *testing.T
	cb   *cabinRun
	f    *carFaults
	mu   sync.Mutex
	at   time.Time
	st   map[string]any // nil: the plugin does not answer
	out  chan string    // the words she says, as a person would read them
	lev  []string
	owed map[string]int // questions that were told late, so often
}

// toldLate waits until what was owed is told, as her log has it: the question, and after it an answer.
// (Late, her core tells how the car stands then, and not what the question said of it.)
func (r *faultsRun) toldLate(question string) {
	r.t.Helper()
	said := regexp.MustCompile(` ?car\(\w+\)`)
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		n, asked := 0, false
		for _, x := range rows(r.t, r.cb.home, "ontology", "crossing") {
			var c struct{ Cause, From, What string }
			json.Unmarshal([]byte(x), &c)
			if !strings.HasSuffix(c.Cause, "(told late)") {
				continue
			}
			if asked && c.From == "director" && !strings.HasPrefix(c.What, "busy") {
				n++
			}
			asked = c.From == "link" && said.ReplaceAllString(c.What, "") == said.ReplaceAllString(question, "")
		}
		if n >= r.owed[question] {
			return
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("her rules were not told in a minute: %s", question)
		}
	}
}

// stood, gone: longer than the contract's two spans.
func (r *faultsRun) stood() time.Duration { return r.f.c.Stands + time.Second }
func (r *faultsRun) gone() time.Duration  { return r.f.c.Absent + time.Second }

func startFaults(t *testing.T, rules, home string, at time.Time, keep bool, f func(*faultsRun)) {
	t.Helper()
	was := faultBeats
	faultBeats = time.Hour // the test beats
	defer func() { faultBeats = was }()
	sm := standIn(t, "DRIVING")
	runningWith(t, Options{Home: home, Rules: []string{rules}, Plugins: []string{t.TempDir()}, RulesKeep: keep}, func(c *Car) {
		if c.faults == nil {
			t.Fatal("nothing of the car's faults: ", rows(t, home, "sys", "faults_none"))
		}
		r := &faultsRun{t: t, cb: &cabinRun{t: t, c: c, sm: sm, home: home, f: c.heardOf}, f: c.faults, at: at, st: map[string]any{}, out: make(chan string, 64), owed: map[string]int{}}
		r.f.now = func() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.at }
		r.f.state = func(context.Context) ([]byte, error) {
			if r.st == nil {
				return nil, errors.New("no answer")
			}
			return json.Marshal(r.st)
		}
		r.f.explain = func(_ context.Context, code string) (string, string) { return "explained " + code, "Advice for it." }
		tell := r.f.tell
		r.f.tell = func(atoms ...string) ([]string, error) {
			out, err := tell(atoms...)
			t.Logf("%s: %v -> %v %v", r.f.now().Format("15:04:05"), atoms, out, err)
			if out == nil && err == nil { // her rules were busy: it is told late, and the test goes on when it was
				r.owed[strings.Join(atoms, " ")]++
				r.toldLate(strings.Join(atoms, " "))
			}
			return out, err
		}
		say := r.f.say
		r.f.say = func(level, key, text, words string) {
			say(level, key, text, words)
			r.lev = append(r.lev, level)
			r.out <- words
		}
		r.road(false)
		f(r)
	})
}

// road: as her world reads it; no wait, the fold is at once.
func (r *faultsRun) road(busy bool) {
	r.t.Helper()
	for _, p := range []string{"Vehicle.Body.Lights.DirectionIndicator.Left.IsSignaling", "Vehicle.Body.Lights.DirectionIndicator.Right.IsSignaling",
		"Vehicle.ADAS.EBA.IsEngaged", "Vehicle.ADAS.ESC.IsEngaged"} {
		r.cb.put(p, false)
	}
	r.cb.put("Vehicle.Body.Windshield.Front.Wiping.Mode", "SLOW")
	r.cb.put("Vehicle.ADAS.ABS.IsEngaged", busy)
	want := map[bool]string{true: "road(busy)", false: "road(calm)"}[busy]
	if got := r.f.road(); got != want {
		r.t.Fatalf("the road: %q, want %q", got, want)
	}
}

func (r *faultsRun) car(word, want string) {
	r.t.Helper()
	r.cb.sm.say(word)
	for deadline := time.Now().Add(5 * time.Second); r.f.car() != want; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			r.t.Fatalf("the car: %s, want %s", r.f.car(), want)
		}
	}
}

// reports: the plugin's state from now on.
func (r *faultsRun) reports(rows ...map[string]any) {
	r.st = map[string]any{"car": "DIAG_HEARD", "car_signals": "DIAG_HEARD", "fault": rows}
}

func carFault(code, title, part, drive, weight string) map[string]any {
	return map[string]any{"code": code, "title": title, "part": part, "drive": drive, "weight": weight, "origin": "DIAG_CAR", "status": "DIAG_PRESENT"}
}

// pass: so long goes by, a look a second; then what she said is exactly WANT (each a part of what she says, in any order).
func (r *faultsRun) pass(d time.Duration, want ...string) {
	r.t.Helper()
	for end := r.f.now().Add(d); ; {
		r.f.beat(context.Background())
		r.mu.Lock()
		over := !r.at.Before(end)
		r.at = r.at.Add(time.Second)
		r.mu.Unlock()
		if over {
			break
		}
	}
	r.says(want...)
}

// says: what she said since the last look. What her rules concluded late comes from a goroutine of its own: it is waited for.
func (r *faultsRun) says(want ...string) {
	r.t.Helper()
	var got []string
	after := time.After(5 * time.Second)
	if len(want) == 0 {
		after = time.After(300 * time.Millisecond)
	}
wait:
	for len(got) < len(want) || len(want) == 0 {
		select {
		case w := <-r.out:
			got = append(got, w)
		case <-after:
			break wait
		}
	}
	for len(r.out) > 0 {
		got = append(got, <-r.out)
	}
	left := slices.Clone(got)
	for _, w := range want {
		i := slices.IndexFunc(left, func(s string) bool { return strings.Contains(s, w) })
		if i < 0 {
			r.t.Fatalf("she said %q, want %q", got, want)
		}
		left = slices.Delete(left, i, i+1)
	}
	if len(left) > 0 {
		r.t.Fatalf("she said %q, want %q", got, want)
	}
}

func TestWhatTheCarReportsIsToldByHerRules(t *testing.T) {
	rules := faultRules(t)
	at := time.Unix(1_800_000_000, 0)
	brakes := carFault("C1234", "Brake pressure low", "braking", "DIAG_DRIVE_CAREFULLY", "DIAG_NOW")
	run := func(name string, keep bool, f func(*faultsRun)) {
		t.Run(name, func(t *testing.T) { startFaults(t, rules, startHome(t), at, keep, f) })
	}

	// What is over is not said on a busy road, and is said when the road turns calm, though nothing is reported any more and
	// nobody asks anything. CONTROL: on a road that stays busy it is not said.
	run("gone on a busy road, said when the road turns calm", true, func(r *faultsRun) {
		r.reports(brakes)
		r.pass(r.stood(), "Brake pressure low")
		r.road(true)
		r.reports()
		r.pass(2 * r.gone())
		r.road(false)
		r.pass(3*time.Second, "no longer reports this: Brake pressure low.")
		r.road(true)
		r.road(false)
		r.pass(3 * time.Second)
	})
	run("comes once, comes and goes, worse, gone, back", true, func(r *faultsRun) {
		r.reports(brakes)
		r.pass(0) // it has not stood
		r.pass(r.stood(), "The car reports: Brake pressure low. Advice for it.")
		if r.lev[0] != "urgent" {
			t.Errorf("level %s", r.lev[0])
		}
		r.pass(2 * time.Minute)
		for range 4 { // comes and goes inside the span: one report
			r.reports()
			r.pass(r.gone() / 2)
			r.reports(brakes)
			r.pass(r.stood())
		}
		stop := carFault("C9999", "Brake circuit failed", "braking", "DIAG_STOP_SAFELY", "DIAG_NOW")
		r.reports(brakes, stop)
		r.pass(r.stood(), "More serious now: Brake circuit failed.")
		r.reports(brakes) // milder: nothing
		r.pass(time.Minute)
		r.reports()
		r.pass(r.gone(), "The car no longer reports this: Brake circuit failed.")
		r.pass(3 * time.Minute)
		r.reports(brakes)
		r.pass(r.stood(), "The car reports again: Brake pressure low.")
	})

	run("the plugin silent, then heard", true, func(r *faultsRun) {
		r.reports(brakes)
		r.pass(r.stood(), "Brake pressure low")
		r.st = nil
		r.pass(3 * r.gone()) // silence clears nothing and is no news
		r.reports(brakes)
		r.pass(time.Minute)
		r.reports() // control: heard, and without it
		r.pass(r.gone(), "no longer reports this: Brake pressure low.")
	})

	run("two of one group", true, func(r *faultsRun) {
		r.reports(carFault("C1", "Brake wear", "braking", "DIAG_DRIVE_CAREFULLY", "DIAG_WHEN_PARKED"))
		r.pass(time.Minute) // driving: it waits
		r.reports(carFault("C1", "Brake wear", "braking", "DIAG_DRIVE_CAREFULLY", "DIAG_WHEN_PARKED"),
			carFault("C2", "Steering assistance weak", "steering", "DIAG_DRIVE_CAREFULLY", "DIAG_WHEN_PARKED"))
		r.pass(r.stood(), "together: Brake wear; Steering assistance weak. Stop where it is safe")
		r.pass(time.Minute)
	})
	run("two of no group", true, func(r *faultsRun) { // its control
		r.reports(carFault("C1", "Brake wear", "braking", "DIAG_DRIVE_CAREFULLY", "DIAG_WHEN_PARKED"),
			carFault("B2", "Seat heater out", "comfort_function", "DIAG_DRIVE_CAREFULLY", "DIAG_WHEN_PARKED"))
		r.pass(time.Minute)
		r.car("PARKED", "parked") // and what waited for the car to stand is said there, kept between the questions
		r.pass(0, "Brake wear", "Seat heater out")
		r.pass(time.Minute)
	})

	run("a busy road holds what is not grave", true, func(r *faultsRun) {
		r.car("PARKED", "parked")
		r.road(true)
		r.reports(carFault("L1", "Lamp out", "lamps", "DIAG_DRIVE_ON", "DIAG_WHEN_PARKED"))
		r.pass(time.Minute)
		r.road(false)
		r.pass(0, "Lamp out")
	})

	run("asked, and left by the one at the wheel", true, func(r *faultsRun) {
		r.reports(brakes)
		r.pass(r.stood(), "Brake pressure low")
		ctx := context.Background()
		turn := func(from, what, system string) string {
			t.Helper()
			status, text := r.cb.c.turn.told(dialoguegate.WithFrom(ctx, from), map[string]any{"what": what, "car_system": system})
			if status != "done" {
				t.Fatalf("%s %s: %s %s", what, system, status, text)
			}
			return text
		}
		if got := turn(dialoguegate.FromUnknown, "fault_asked", "braking"); !strings.Contains(got, "Brake pressure low") || !strings.Contains(got, "Advice for it.") {
			t.Errorf("asked about the brakes: %q", got)
		}
		r.says()                                                                                                                          // the answer is the turn's, and is no note beside it
		if got := turn(dialoguegate.FromUnknown, "fault_asked", "steering"); !strings.HasPrefix(got, "The car reports nothing of that") { // control: nothing is open there
			t.Errorf("asked about the steering: %q", got)
		}
		r.says()
		// asked through the plugin's tool: the answer is the plugin's, and hers is not said beside it
		r.f.done(faultExplain, map[string]any{"code": "C1234"})
		r.says()

		// a new drive reminds of it once
		drive := func(want ...string) {
			t.Helper()
			r.car("PARKED", "parked")
			r.pass(0)
			r.car("DRIVING", "driving")
			r.pass(0, want...)
			r.pass(time.Minute)
		}
		drive("Still reported by the car: Brake pressure low.")
		waits := func(from string, want ...string) {
			t.Helper()
			r.road(true)
			drive()
			if from != "" {
				left := turn(from, "fault_left", "braking")
				if wheel := from == dialoguegate.FromWheel; strings.Contains(left, "I will leave it for this drive") != wheel || !wheel && left != turnNothing {
					t.Errorf("left, said from %s: %q", from, left)
				}
			}
			r.road(false)
			r.pass(0, want...)
		}
		waits("", "Still reported")
		waits(dialoguegate.FromUnknown, "Still reported") // who speaks is not known: it leaves nothing
		waits(dialoguegate.FromElsewhere, "Still reported")
		waits(dialoguegate.FromWheel)
		drive("Still reported")
	})

	t.Run("a start with an open report", func(t *testing.T) {
		var later time.Time
		told := func() string {
			home := startHome(t)
			startFaults(t, rules, home, at, true, func(r *faultsRun) {
				r.reports(brakes)
				r.pass(r.stood(), "Brake pressure low")
				later = r.f.now()
			})
			return home
		}
		startFaults(t, rules, told(), later, true, func(r *faultsRun) {
			r.reports(brakes)
			r.pass(2 * time.Minute) // neither news nor a new drive
			r.reports()
			r.pass(r.gone(), "no longer reports this: Brake pressure low.") // that it was told is the rules' own, kept over the start
		})
		startFaults(t, rules, told(), later, true, func(r *faultsRun) { // gone meanwhile: its title is the plugin's for the code
			r.reports()
			r.pass(r.gone(), "no longer reports this: explained C1234.")
		})
		// control: another home knows nothing of it
		startFaults(t, rules, startHome(t), later, true, func(r *faultsRun) {
			r.reports(brakes)
			r.pass(r.stood(), "Brake pressure low")
		})
	})

	run("rules.keep off", false, func(r *faultsRun) { // the control of what is kept
		r.reports(brakes)
		r.pass(r.stood(), "Brake pressure low")
		r.reports()
		r.pass(r.gone()) // nobody knows that it was told
	})

	t.Run("her log", func(t *testing.T) {
		home := startHome(t)
		startFaults(t, rules, home, at, true, func(r *faultsRun) {
			r.reports(brakes)
			r.st["vin"], r.st["latitude"], r.st["value"] = "TESTVEHICLE000001", 12.345678, 98.7654
			r.pass(r.stood(), "Brake pressure low")
		})
		b, err := os.ReadFile(LogPath(home))
		if err != nil {
			t.Fatal(err)
		}
		if wal, err := os.ReadFile(LogPath(home) + "-wal"); err == nil {
			b = append(b, wal...)
		}
		for _, no := range []string{"TESTVEHICLE000001", "12.345678", "98.7654"} {
			if strings.Contains(string(b), no) {
				t.Errorf("her log has %s", no)
			}
		}
		if !strings.Contains(string(b), "C1234") { // control: the log was read
			t.Error("her log has no code")
		}
		if n := rows(t, home, "view", "note"); slices.ContainsFunc(n, func(s string) bool { return strings.Contains(s, "C1234") }) {
			t.Errorf("a code is in her words: %v", n)
		}
	})
}

// A contract that is not there: she starts without, and says so in her log. (The personality the pin has.)
func TestNoContractNoFaults(t *testing.T) {
	home := startHome(t)
	rules := shipped(t, true)
	if err := os.Remove(filepath.Join(rules, "domains", faults.File)); err != nil {
		t.Fatal(err)
	}
	runningWith(t, Options{Home: home, Rules: []string{rules}, Plugins: []string{t.TempDir()}}, func(c *Car) {
		if c.faults != nil {
			t.Error("faults with no contract of them")
		}
	})
	if len(rows(t, home, "sys", "faults_none")) != 1 {
		t.Error("her log does not say so")
	}
}

// faultUnit: the acting alone, without rules: what was concluded in, her words out.
func faultUnit(t *testing.T) (*carFaults, *[]string) {
	c := &faults.Contract{Family: []string{"thing", "sail", "rudder"}, Unknown: "thing", Stands: time.Second, Absent: time.Minute}
	var said []string
	at := time.Unix(1000, 0)
	f := &carFaults{c: c, explain: func(context.Context, string) (string, string) { return "", "" },
		w:   faults.New(c, []faults.Kept{{System: "sail", Drive: "on", Code: "A1"}, {System: "rudder", Drive: "stop", Code: "B1"}}, faults.On, nil),
		say: func(level, key, text, words string) { said = append(said, level+" "+key+": "+words) }, log: func(string, map[string]any) {}, now: func() time.Time { return at }}
	return f, &said
}

// A word goes when moment lets it go, told late too; without, it waits; and a safe drive is never claimed.
func TestAWordGoesWhenMomentLetsIt(t *testing.T) {
	f, said := faultUnit(t)
	f.conclude(context.Background(), "fault_says(sail,first_warning,on)", "word_waits(talk)")
	f.concluded("busy: not asked")
	f.concluded("")
	if len(*said) != 0 {
		t.Fatal(*said)
	}
	f.conclude(context.Background(), "word_goes(talk)")
	if want := []string{"important+asleep faults sail: The car reports: " + faultUnexplained + "."}; !slices.Equal(*said, want) {
		t.Fatalf("%q", *said)
	}
	*said = nil
	f, said = faultUnit(t)
	f.concluded("fault_member(sail,rudder) word_goes(grave) level_is(x,y) fault_says(rudder,worse,stop)") // told late: one line
	if len(*said) != 1 || !strings.HasPrefix((*said)[0], "urgent faults rudder: More serious now: ") || !strings.HasSuffix((*said)[0], faultDrive["stop"]) {
		t.Fatalf("%q", *said)
	}
}

// THAT A FAULT IS OVER, OR BACK, IS GIVEN TO HER MIND AS THE CAR'S OWN WHOLE SENTENCE, its first words say which, and several
// that are over at once are one sentence. CONTROL: a first warning is hers to put in words.
func TestWhatIsOverIsSaidAsAWholeSentence(t *testing.T) {
	titles := map[string]string{"A1": "The sail has a tear.", "B1": "The rudder is stiff"}
	for name, x := range map[string]struct{ concluded, key, words string }{
		"one":            {"fault_gone(sail) word_goes(talk)", "faults sail", "The car no longer reports this: The sail has a tear."},
		"several":        {"fault_gone(sail) fault_gone(rudder) word_goes(talk)", "faults sail rudder", "The car no longer reports these: The sail has a tear; The rudder is stiff."},
		"back":           {"fault_says(rudder,back_again,on) word_goes(talk)", "faults rudder", "The car reports again: The rudder is stiff. Look at it."},
		"CONTROL: first": {"fault_says(rudder,first_warning,on) word_goes(talk)", "faults rudder", "The car reports: The rudder is stiff. Look at it."},
	} {
		f, _ := faultUnit(t)
		f.explain = func(_ context.Context, code string) (string, string) { return titles[code], "Look at it." }
		var keys, texts, words []string
		f.say = func(_, key, text, w string) {
			keys, texts, words = append(keys, key), append(texts, text), append(words, w)
		}
		f.concluded(x.concluded)
		if len(words) != 1 || words[0] != x.words || keys[0] != x.key {
			t.Errorf("%s: %q %q, want %q %q", name, keys, words, x.key, x.words)
			continue
		}
		whole := strings.Contains(texts[0], "whole and from its first word: \""+x.words+"\"")
		if whole != (name != "CONTROL: first") {
			t.Errorf("%s: her mind is given %q", name, texts[0])
		}
	}
	// beside another word, each keeps its place
	f, said := faultUnit(t)
	f.concluded("fault_gone(sail) fault_says(thing,worse,stop) fault_gone(rudder) word_goes(talk)")
	if len(*said) != 2 || !strings.Contains((*said)[0], "no longer reports these") || !strings.Contains((*said)[1], "More serious now") {
		t.Errorf("%q", *said)
	}
}

// What changed is told until her rules have it, for ten minutes of looks; it is not heaped up meanwhile.
func TestABeatHerRulesFailedAtIsToldAgain(t *testing.T) {
	for fails, want := range map[int]int{0: 1, 2: 1, 99: 1, faultHolds - 1: 1, faultHolds: 0} {
		f, _ := faultUnit(t)
		f.w = faults.New(f.c, nil, faults.On, func(sw.Event) {})
		at, came := time.Unix(1000, 0), 0
		f.now = func() time.Time { return at }
		f.car, f.road = func() string { return "driving" }, func() string { return "" }
		f.seen = "driving " // the car and the road are as they were: no question of their own goes before this one
		f.state = func(context.Context) ([]byte, error) {
			return []byte(`{"car":"DIAG_HEARD","fault":[{"code":"A1","part":"sail","origin":"DIAG_CAR"}]}`), nil
		}
		left := fails
		f.tell = func(atoms ...string) ([]string, error) {
			if !slices.Contains(atoms, "road(road_unknown)") || !slices.Contains(atoms, "car(driving)") {
				t.Fatalf("told %v", atoms)
			}
			if left > 0 {
				left--
				return nil, errors.New("busy")
			}
			if slices.Contains(atoms, "fault_came(sail,parked,unknown)") {
				came++
			}
			return []string{}, nil
		}
		for range faultHolds + 10 {
			f.beat(context.Background())
			at = at.Add(time.Second)
		}
		if len(f.owed) > 1 { // what fails is not heaped up
			t.Errorf("%d failures: %d still owed", fails, len(f.owed))
		}
		if came != want {
			t.Errorf("%d failures: told %d times, want %d", fails, came, want)
		}
	}
}

// A code in the plugin's words, from its tool's answer; no answer, and none.
func TestACodeInThePluginsWords(t *testing.T) {
	var asked map[string]any
	status, text := "ok", `{"advice":"Have it looked at.","fault":{"title":"Lamp out"}}`
	explain := explainBy(func(_ context.Context, tool string, args map[string]any) (string, string) {
		asked = args
		return status, text
	})
	if title, advice := explain(context.Background(), "L1"); title != "Lamp out" || advice != "Have it looked at." || asked["code"] != "L1" {
		t.Errorf("%q %q, asked %v", title, advice, asked)
	}
	for _, x := range [][2]string{{"failed", text}, {"ok", "no JSON"}} {
		status, text = x[0], x[1]
		if title, advice := explain(context.Background(), "L1"); title+advice != "" {
			t.Errorf("%v: %q %q", x, title, advice)
		}
	}
}
