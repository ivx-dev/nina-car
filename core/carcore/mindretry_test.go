package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// awayMind: a mind whose network is away until up is set; her status says what a dialogue's would.
type awayMind struct {
	mu        sync.Mutex
	up        bool
	why       string // her status's unreachable while not reached
	connected bool
	tries     []time.Time
	logged    []string
}

func (f *awayMind) reach() mindReach {
	return mindReach{
		unreachable: func() string {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.connected {
				return ""
			}
			return f.why
		},
		connect: func(context.Context) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.tries = append(f.tries, time.Now())
			if !f.up {
				return errors.New("dial: no route")
			}
			f.connected = true
			return nil
		},
		log: func(kind string, _ map[string]any) { f.mu.Lock(); f.logged = append(f.logged, kind); f.mu.Unlock() },
	}
}

func (f *awayMind) count() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.tries), append([]string(nil), f.logged...)
}

// goTry: tryMind until the test ends; it has returned before fastMind's waits are put back (cleanups run last first).
func goTry(t *testing.T, m mindReach) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { tryMind(ctx, m); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

func fastMind(t *testing.T, first, most time.Duration) {
	was1, was2, was3, was4 := retryFirst, retryMost, retryJitter, mindLook
	retryFirst, retryMost, retryJitter, mindLook = first, most, func() float64 { return 1 }, first
	t.Cleanup(func() { retryFirst, retryMost, retryJitter, mindLook = was1, was2, was3, was4 })
}

// While she is unreachable for the network her mind is tried again, the wait doubling to its most; when the network
// comes back she is reached within the wait, without a restart; her log says each change once. CONTROL: no tries while
// she is reached.
func TestHerMindIsTriedAgainWithBackoff(t *testing.T) {
	fastMind(t, 20*time.Millisecond, 80*time.Millisecond)
	f := &awayMind{why: "I can't reach my mind just now."}
	goTry(t, f.reach())
	time.Sleep(400 * time.Millisecond)
	n, logged := f.count()
	// 20, then 40, then 80 each: about 20+40+80+80+80 = 300 ms for five; at most seven in 400 ms, at least four
	if n < 4 || n > 7 {
		t.Fatalf("%d tries in 400 ms with waits 20, 40, then 80 ms", n)
	}
	f.mu.Lock()
	for i := 3; i < len(f.tries); i++ {
		if gap := f.tries[i].Sub(f.tries[i-1]); gap < 70*time.Millisecond {
			t.Fatalf("try %d came %v after the last: the wait does not stay at its most", i, gap)
		}
	}
	f.up = true
	f.mu.Unlock()
	if len(logged) != 1 || logged[0] != "mind_unreached" {
		t.Fatalf("her log while away: %v, want one mind_unreached", logged)
	}
	deadline := time.Now().Add(200 * time.Millisecond) // within the longest wait, and some
	for f.reach().unreachable() != "" {
		if time.Now().After(deadline) {
			t.Fatal("the network came back, and she was not reached within the wait")
		}
		time.Sleep(5 * time.Millisecond)
	}
	reached, logged := f.count()
	if logged[len(logged)-1] != "mind_reached" {
		t.Fatalf("her log after she is reached: %v", logged)
	}
	time.Sleep(150 * time.Millisecond)
	if n, _ := f.count(); n != reached {
		t.Fatalf("CONTROL: reached, her mind was tried %d more times", n-reached)
	}
}

// With no key nothing is tried: only placing a key mends it, and her status already says so.
func TestHerMindIsNotTriedWithoutAKey(t *testing.T) {
	fastMind(t, 10*time.Millisecond, 20*time.Millisecond)
	f := &awayMind{why: noKeyWords}
	goTry(t, f.reach())
	time.Sleep(120 * time.Millisecond)
	if n, logged := f.count(); n != 0 || len(logged) != 0 {
		t.Fatalf("with no key: %d tries, log %v", n, logged)
	}
	f.mu.Lock()
	f.why = "I can't reach my mind just now." // CONTROL: the network's words are tried
	f.mu.Unlock()
	time.Sleep(60 * time.Millisecond)
	if n, _ := f.count(); n == 0 {
		t.Fatal("CONTROL: unreachable for the network, and nothing was tried")
	}
}

// The car whole, with her real dialogue: her mind away at her start (its own key file not there yet, as a network
// that is not there: her mind cannot be dialled, and the car has its key), so her status says unreachable in the
// network's words and her panel says so; it comes back (the file is placed), and within the wait she is reached, her
// status cleared and her panel's too, with no restart. CONTROL: while it is away her status stays unreachable.
func TestACarReachesHerMindWhenTheNetworkComesBack(t *testing.T) {
	fastMind(t, 50*time.Millisecond, 200*time.Millisecond)
	home, mindKey := homeWithMindAway(t)
	runningCar(t, home, nil, func(c *Car) {
		why := c.D.Status().Unreachable
		if why == "" || why == noKeyWords {
			t.Fatalf("her mind away at her start: her status's unreachable is %q, want the network's words", why)
		}
		time.Sleep(400 * time.Millisecond) // several tries, all failing
		if s := c.D.Status(); s.Unreachable == "" || s.Mind {
			t.Fatalf("CONTROL: her mind still away, and her status says mind %v, unreachable %q", s.Mind, s.Unreachable)
		}
		if err := os.WriteFile(mindKey, []byte("KEY=test-only\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(time.Second)
		for c.D.Status().Unreachable != "" {
			if time.Now().After(deadline) {
				t.Fatalf("the network came back, and her status still says %q", c.D.Status().Unreachable)
			}
			time.Sleep(10 * time.Millisecond)
		}
		status, body, err := c.D.PanelCall(context.Background(), "GET", "/api/state", nil)
		var st struct{ Status map[string]any }
		if err != nil || status != 200 || json.Unmarshal(body, &st) != nil {
			t.Fatalf("her panel's state: %d %v", status, err)
		}
		if u, _ := st.Status["unreachable"].(string); u != "" {
			t.Fatalf("her panel still says unreachable: %q", u)
		}
		kinds := map[string]int{}
		for wait := time.Now().Add(time.Second); kinds["mind_reached"] == 0 && time.Now().Before(wait); time.Sleep(10 * time.Millisecond) {
			kinds = map[string]int{} // the row comes just after her status is read clear: by this test's look too
			c.Log.Read(context.Background(), 0, func(e nlog.Event) error {
				if strings.HasPrefix(e.Kind, "mind_") {
					kinds[e.Kind]++
				}
				return nil
			}, "sys")
		}
		if kinds["mind_unreached"] != 1 || kinds["mind_reached"] != 1 {
			t.Fatalf("her log's rows of her mind's reach: %v, want one of each", kinds)
		}
	})
}

// homeWithMindAway: a car's home with its key, whose mind has a key file of its own that is not there yet.
func homeWithMindAway(t *testing.T) (home, mindKey string) {
	t.Helper()
	home = startHome(t)
	carKey, mindKey := filepath.Join(home, "car.key"), filepath.Join(home, "mind.env")
	if err := os.WriteFile(carKey, []byte("test-only\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	lines, keyed, minded := strings.Split(string(cfg), "\n"), 0, 0
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, "key:"):
			lines[i], keyed = "key: "+carKey, keyed+1
		case strings.HasPrefix(l, "  mind_url:"):
			lines[i], minded = l+"\n  mind_key: "+mindKey, minded+1
		}
	}
	if keyed != 1 || minded != 1 {
		t.Fatalf("her config has changed its form: %d key lines, %d mind_url lines", keyed, minded)
	}
	if err := os.WriteFile(ConfigPath(home), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, mindKey
}

// A car's levels (carLevels): as Nina Live hears on the same array, set over her own config's; her voice's level is not
// taken; the barge by level only with the array's reference. CONTROL: without the reference her barge is as configured.
func TestACarTellsAVoiceAsNinaLiveOnTheArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialogue.yaml")
	if err := os.WriteFile(path, defaultConfig, 0o600); err != nil {
		t.Fatal(err)
	}
	load := func() *dialogue.Config {
		cfg, err := dialogue.LoadConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	plain, mono, array := load(), load(), load()
	for _, cfg := range []*dialogue.Config{mono, array} { // a home's own values, other than the car's
		cfg.Audio.VADMode, cfg.Audio.Hang, cfg.Audio.MinLevel, cfg.Audio.MaxUtt = 1, time.Second, -60, time.Minute
	}
	carLevels(mono, false, 0)
	carLevels(array, true, 0)
	for name, cfg := range map[string]*dialogue.Config{"mono": mono, "array": array} {
		a := cfg.Audio
		if a.VADMode != 3 || a.Hang != 700*time.Millisecond || a.MinLevel != -38 || a.MaxUtt != 25*time.Second {
			t.Fatalf("%s: vad %d, hang %v, min %v, max %v", name, a.VADMode, a.Hang, a.MinLevel, a.MaxUtt)
		}
		if a.Level != plain.Audio.Level {
			t.Fatalf("%s: her voice's level changed from %v to %v", name, plain.Audio.Level, a.Level)
		}
	}
	if array.Audio.Barge != -1 || array.Audio.BargeLevel != -38 {
		t.Fatalf("with the reference: barge %v, barge_level %v, want -1 and -38", array.Audio.Barge, array.Audio.BargeLevel)
	}
	if mono.Audio.Barge != plain.Audio.Barge || mono.Audio.BargeLevel != plain.Audio.BargeLevel {
		t.Fatalf("CONTROL: without the reference her barge changed: %v %v", mono.Audio.Barge, mono.Audio.BargeLevel)
	}
}

// A machine's own floor (-mic-floor): a laptop's microphone hears from -60, as Nina Live there (at -38 Nina Qt on a PC
// lost the "Hey" of "Hey Nina", 27 December 2026); the rest of the car's levels stay. CONTROL: 0 is the array's -38.
func TestAMachineSetsItsOwnFloor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialogue.yaml")
	if err := os.WriteFile(path, defaultConfig, 0o600); err != nil {
		t.Fatal(err)
	}
	laptop, car := mustLoad(t, path), mustLoad(t, path)
	carLevels(laptop, false, -60)
	carLevels(car, false, 0)
	if a := laptop.Audio; a.MinLevel != -60 || a.VADMode != 3 || a.Hang != 700*time.Millisecond || a.MaxUtt != 25*time.Second {
		t.Fatalf("a laptop's floor: min %v, vad %d, hang %v, max %v", a.MinLevel, a.VADMode, a.Hang, a.MaxUtt)
	}
	if car.Audio.MinLevel != -38 {
		t.Fatalf("CONTROL: no floor given: %v, want the array's -38", car.Audio.MinLevel)
	}
}

func mustLoad(t *testing.T, path string) *dialogue.Config {
	t.Helper()
	cfg, err := dialogue.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Her dialogue's own microphone and speaker (-audio): Nina Live's audio part, key by key over the car's levels; what it
// does not name stays the car's. CONTROL: no file, and her config's device is the car's "none"; a file with no audio
// part is refused, not taken as "nothing to change".
func TestHerDialogueHearsAsNinaLive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialogue.yaml")
	if err := os.WriteFile(path, defaultConfig, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, plain := mustLoad(t, path), mustLoad(t, path)
	carLevels(cfg, false, 0)
	carLevels(plain, false, 0)
	live := filepath.Join(t.TempDir(), "audio.yaml")
	os.WriteFile(live, []byte("audio:\n  device: pulse:nina_ec_source\n  out: pulse:nina_ec_sink\n  channels: 1\n  ref: -1\n  echo_cancel: 'aec_method=webrtc'\n  barge_level: -52\n  min_level: -60\n"), 0o600)
	if err := byDialogue(cfg, live); err != nil {
		t.Fatal(err)
	}
	a := cfg.Audio
	if a.Device != "pulse:nina_ec_source" || a.Out != "pulse:nina_ec_sink" || a.EchoCancel != "aec_method=webrtc" || a.BargeLevel != -52 || a.MinLevel != -60 {
		t.Fatalf("Nina Live's audio not taken: %+v", a)
	}
	if a.VADMode != 3 || a.Hang != 700*time.Millisecond {
		t.Fatalf("what it does not name is not the car's: vad %d hang %v", a.VADMode, a.Hang)
	}
	if plain.Audio.Device != "none" {
		t.Fatalf("CONTROL: without it her device is %q, want the car's none", plain.Audio.Device)
	}
	empty := filepath.Join(t.TempDir(), "empty.yaml")
	os.WriteFile(empty, []byte("dialog: {}\n"), 0o600)
	if err := byDialogue(mustLoad(t, path), empty); err == nil {
		t.Fatal("a file with no audio part was taken")
	}
}

// With -audio the car's own sound is not started (her microphone is her dialogue's, never shut while she speaks).
// CONTROL: with Sound alone it is.
func TestWithHerOwnAudioTheCarsSoundIsNotStarted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "audio.yaml")
	os.WriteFile(file, []byte("audio:\n  device: none\n"), 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d, _ := os.MkdirTemp("/tmp", "nca")
	defer os.RemoveAll(d)
	port := filepath.Join(d, "audio.sock") // ivx-audiod's: her voice's turn is asked there by whichever plays it
	for i, c := range []struct {
		o           Options
		ears, voice bool
	}{
		{Options{Home: startHome(t), Sound: true, Audio: file}, false, false},
		{Options{Home: startHome(t), Sound: true}, true, false},
		{Options{Home: startHome(t), Audio: file, AudioPort: port}, false, true},
		{Options{Home: startHome(t), Sound: true, AudioPort: port}, true, false}, // the car's sound asks for it itself
	} {
		c.o.Grpc = "unix:" + filepath.Join(d, fmt.Sprintf("core%d.sock", i))
		car, err := Open(ctx, c.o)
		if err != nil {
			t.Fatal(err)
		}
		if (car.ears != nil) != c.ears {
			t.Fatalf("audio %q: the car's own sound started %v, want %v", c.o.Audio, car.ears != nil, c.ears)
		}
		if (car.voice != nil) != c.voice {
			t.Fatalf("audio %q port %q: her voice's own turn %v, want %v", c.o.Audio, c.o.AudioPort, car.voice != nil, c.voice)
		}
	}
}

// The car's own audio parts, by name: the array's two channels with its reference and a barge by margin (its echo the
// array's to cancel: no echo_cancel, which needs PulseAudio's pactl, not in a car), and a plain PipeWire microphone with
// a barge by level. Both are PipeWire's own streams. CONTROL: a name that is none of them is a path, and refused.
func TestTheCarsOwnAudioByName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialogue.yaml")
	if err := os.WriteFile(path, defaultConfig, 0o600); err != nil {
		t.Fatal(err)
	}
	array, plain := mustLoad(t, path), mustLoad(t, path)
	if err := byDialogue(array, "respeaker"); err != nil {
		t.Fatal(err)
	}
	if a := array.Audio; a.Device != "pipewire:ivx_respeaker_speech_ref" || a.Channels != 2 || a.Speech != 0 || a.Ref != 1 ||
		a.Out != "pipewire:" || a.Barge != 12 || a.BargeLevel != 0 || a.EchoCancel != "" {
		t.Fatalf("respeaker: %+v", a)
	}
	if err := byDialogue(plain, "pipewire"); err != nil {
		t.Fatal(err)
	}
	if a := plain.Audio; a.Device != "pipewire:" || a.Channels != 1 || a.Ref != -1 || a.Out != "pipewire:" || a.Barge != -1 || a.BargeLevel != -38 {
		t.Fatalf("pipewire: %+v", a)
	}
	if err := byDialogue(mustLoad(t, path), "no-such-audio"); err == nil {
		t.Fatal("CONTROL: a name that is none of the car's was taken")
	}
}

// A board's own levels over the array's part, as its configuration package gives them (NINA_MIC_ARGS): the floor
// (-mic-floor, carLevels before the part) stays through the part, the margin (-barge-margin) is set after it; neither
// given, the part's and the car's. pi4-nuc-5, 30 December 2026: the array at gain 4, floor -43, margin 0.5.
func TestTheBoardsLevelsOverTheArraysPart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialogue.yaml")
	if err := os.WriteFile(path, defaultConfig, 0o600); err != nil {
		t.Fatal(err)
	}
	pi, plain := mustLoad(t, path), mustLoad(t, path)
	carLevels(pi, false, -43)
	if err := byDialogue(pi, "respeaker"); err != nil {
		t.Fatal(err)
	}
	boardLevels(pi, 0.5)
	if pi.Audio.MinLevel != -43 || pi.Audio.Barge != 0.5 {
		t.Fatalf("the board's: floor %v, margin %v", pi.Audio.MinLevel, pi.Audio.Barge)
	}
	carLevels(plain, false, 0)
	if err := byDialogue(plain, "respeaker"); err != nil {
		t.Fatal(err)
	}
	boardLevels(plain, 0)
	if plain.Audio.MinLevel != -38 || plain.Audio.Barge != 12 {
		t.Fatalf("CONTROL, none given: floor %v, margin %v", plain.Audio.MinLevel, plain.Audio.Barge)
	}
	// with -array-state her config keeps the shipped ones, and the board's are hers only while the array holds
	if board, shipped := arrayLevels(plain, -43, 0.5); board != (levels{-43, 0.5}) || shipped != (levels{-38, 12}) {
		t.Fatalf("the board's %v and the shipped %v", board, shipped)
	}
	if board, _ := arrayLevels(plain, 0, 0); board != (levels{-38, 12}) {
		t.Fatalf("no board's flags: the board's are the shipped, %v", board)
	}
}
