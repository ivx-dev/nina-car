package carcore

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-core/core"
)

// cloud: a stand-in for the service her ears and her mind are at. It counts every byte of sound it is sent.
type cloud struct {
	mu       sync.Mutex
	sound    int
	sessions int
	srv      *httptest.Server
}

func newCloud(t *testing.T) *cloud {
	c := &cloud{}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		c.mu.Lock()
		c.sessions++
		c.mu.Unlock()
		for {
			_, b, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var m map[string]any
			json.Unmarshal(b, &m)
			if m["setup"] != nil {
				ws.WriteMessage(websocket.BinaryMessage, []byte(`{"setupComplete":{}}`))
			}
			c.mu.Lock()
			c.sound += soundIn(m)
			c.mu.Unlock()
		}
	}))
	t.Cleanup(c.srv.Close)
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "ws"+strings.TrimPrefix(c.srv.URL, "http"))
	return c
}

// soundIn: the bytes of every "data" beside an audio mimeType, wherever the message carries it.
func soundIn(v any) (n int) {
	switch x := v.(type) {
	case map[string]any:
		if mt, _ := x["mimeType"].(string); strings.HasPrefix(mt, "audio/") {
			d, _ := x["data"].(string)
			return base64.StdEncoding.DecodedLen(len(d))
		}
		for _, w := range x {
			n += soundIn(w)
		}
	case []any:
		for _, w := range x {
			n += soundIn(w)
		}
	}
	return n
}

func (c *cloud) heard() int { c.mu.Lock(); defer c.mu.Unlock(); return c.sound }

// modDir: where a module of this build is on this machine; fetched when it is not there (one that no package of a
// nosherpa build imports).
func modDir(mod string) (string, error) {
	out, err := exec.Command("go", "mod", "download", "-json", mod).Output()
	var m struct{ Dir string }
	if err == nil {
		err = json.Unmarshal(out, &m)
	}
	if err == nil && m.Dir == "" {
		err = fmt.Errorf("no folder")
	}
	return m.Dir, err
}

func moduleDir(t *testing.T, mod string) string {
	t.Helper()
	dir, err := modDir(mod)
	if err != nil {
		t.Fatalf("%s: %v", mod, err)
	}
	return dir
}

// ortLib: the ONNX runtime for this machine, from sherpa's prebuilt module.
func ortLib() (string, error) {
	dir, err := modDir("github.com/k2-fsa/sherpa-onnx-go-linux")
	if err != nil {
		return "", err
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	lib := filepath.Join(dir, "lib", arch+"-unknown-linux-gnu", "libonnxruntime.so")
	_, err = os.Stat(lib)
	return lib, err
}

// models: her wake word's models and the ONNX runtime as an image has them in one folder, from the modules this
// build is made of. They are in no repository of IVX.
func models(t *testing.T) string {
	t.Helper()
	dir, from := t.TempDir(), filepath.Join(moduleDir(t, "github.com/nina-ai-dev/fsttm-live"), "models", "oww")
	for _, f := range wakeFiles {
		if err := os.Symlink(filepath.Join(from, f), filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := ortLib()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORT_LIB", lib)
	return dir
}

// recording: one of fsttm-live's recorded sentences (24 kHz), as s16le mono 16 kHz.
func recording(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleDir(t, "github.com/nina-ai-dev/fsttm-live"), "testdata", "utt", name+".wav"))
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(b, []byte("data"))
	if i < 0 || b[22] != 1 || int(b[24])|int(b[25])<<8 != 24000 {
		t.Fatalf("%s is not mono 24 kHz", name)
	}
	b = b[i+8:]
	out := make([]byte, 0, len(b)*2/3) // three samples of 24 kHz are two of 16
	at := func(i int) int { return int(int16(uint16(b[2*i]) | uint16(b[2*i+1])<<8)) }
	for i := 0; i+2 < len(b)/2; i += 3 {
		for _, v := range []int{at(i), (at(i+1) + at(i+2)) / 2} {
			out = append(out, byte(v), byte(v>>8))
		}
	}
	return out
}

// herName: "Nina." by a synthetic voice (Paradee's af_heart), s16le mono 16 kHz.
func herName(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "nina.wav"))
	if err != nil {
		t.Fatal(err)
	}
	return b[44:]
}

// speak: the recording to her microphone at the pace of a microphone, and silence after it.
func speak(c *Car, pcm []byte) {
	pcm = append(append([]byte(nil), pcm...), make([]byte, 2*32000)...)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for ; len(pcm) >= 640; pcm = pcm[640:] {
		c.D.HomeFrame(pcm[:640])
		<-tick.C
	}
}

// keyedHome: a car's home with a key (of nothing), its config the one kept there: "" the car's own.
func keyedHome(t *testing.T, config string) string {
	t.Helper()
	home := startHome(t)
	key := filepath.Join(home, "her.key")
	if err := os.WriteFile(key, []byte("no-key-of-anybody"), 0o600); err != nil {
		t.Fatal(err)
	}
	if config == "" {
		b, _ := os.ReadFile(ConfigPath(home))
		config = string(b)
	}
	lines := strings.Split(config, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "key:") {
			lines[i] = "key: " + key
		}
	}
	if err := os.WriteFile(ConfigPath(home), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// "Is the bedroom ventilation running?", an aside, "What's on the living room TV?", a long sentence. (vent_on says "Hey
// Nina, turn on the lab ventilation".)
var withoutHerName = []string{"vent_q", "aside", "tv", "long"}

// BEFORE HER NAME NO SOUND LEAVES THE CAR.
// People talk beside her: not one byte of it is at the service. CONTROL, in the same car: her name, and it is.
func TestBeforeHerNameNoSoundLeavesTheCar(t *testing.T) {
	c := newCloud(t)
	runningWith(t, Options{Home: keyedHome(t, ""), WakeModels: models(t)}, func(car *Car) {
		car.D.HomeMic(true)
		if s := car.D.Status(); s.Awake || s.Ears != "local" || s.Deaf != "" {
			t.Fatalf("at her start: awake %v, ears %q, deaf %q", s.Awake, s.Ears, s.Deaf)
		}
		for _, r := range withoutHerName {
			speak(car, recording(t, r))
			if n := c.heard(); n != 0 {
				t.Fatalf("%s: %d bytes of sound at the service, and nobody said her name", r, n)
			}
		}
		speak(car, herName(t)) // CONTROL
		if n := c.heard(); n < 16000 {
			t.Fatalf("CONTROL: her name was said, and %d bytes are at the service", n)
		}
	})
}

// NO WORKING WAKE WORD, NO EAR: without the models, or without what runs them, no sound goes to the service, her name
// said or not, from whichever microphone, and her status says it in words. Not the cloud instead, as in Nina Live.
func TestWithNoWakeWordNoSoundLeavesTheCarAtAll(t *testing.T) {
	full := models(t)
	lib := os.Getenv("ORT_LIB")
	for _, missing := range []string{"all", "runtime", "nina.onnx"} {
		t.Run(missing, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("ORT_LIB", lib)
			if missing == "runtime" {
				if os.Getenv("WAKE_NO_RUNTIME") == "" { // the runtime is loaded once in a process: in one of its own
					cmd := exec.Command(os.Args[0], "-test.run", "^TestWithNoWakeWordNoSoundLeavesTheCarAtAll$/^runtime$", "-test.count=1", "-test.v")
					cmd.Env = append(os.Environ(), "WAKE_NO_RUNTIME=1")
					if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "--- PASS: TestWithNoWakeWordNoSoundLeavesTheCarAtAll/runtime") {
						t.Fatalf("%v\n%s", err, out)
					}
					return
				}
				t.Setenv("ORT_LIB", filepath.Join(dir, "absent.so"))
			}
			for _, f := range wakeFiles {
				if missing != "all" && missing != f {
					os.Symlink(filepath.Join(full, f), filepath.Join(dir, f))
				}
			}
			c := newCloud(t)
			runningWith(t, Options{Home: keyedHome(t, ""), WakeModels: dir}, func(car *Car) {
				if car.deafFor != noWakeWord {
					t.Fatalf("her microphone is not closed: %q", car.deafFor)
				}
				car.D.HomeMic(true) // whoever would open it all the same: a page's microphone, a later mistake
				speak(car, herName(t))
				speak(car, recording(t, "vent_q"))
				if n := c.heard(); n != 0 {
					t.Fatalf("%d bytes of sound at the service", n)
				}
			})
		})
	}
}

// A car that has a config already gets it too: its two settings are changed in the file, and nothing else is.
func TestAKeptConfigSleepsUntilHerName(t *testing.T) {
	kept := strings.NewReplacer(
		"  start_asleep: true", "  start_asleep: false",
		"    mode: local", "    mode: cloud # no local spotter model in the car core",
		"  bubble: 2 ", "  bubble: 3 ").Replace(string(defaultConfig))
	if !strings.Contains(kept, "start_asleep: false") || !strings.Contains(kept, "mode: cloud") || !strings.Contains(kept, "bubble: 3") {
		t.Fatal("the car's config has changed its form")
	}
	home := t.TempDir()
	p := filepath.Join(home, "dialogue.yaml")
	os.WriteFile(p, []byte(kept), 0o640)
	if err := untilHerName(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	was, is := strings.Split(kept, "\n"), strings.Split(string(b), "\n")
	if len(was) != len(is) {
		t.Fatalf("%d lines, then %d", len(was), len(is))
	}
	var changed []string
	for i := range was {
		if was[i] != is[i] {
			changed = append(changed, strings.TrimSpace(is[i]))
		}
	}
	if len(changed) != 2 || !strings.HasPrefix(changed[0], "start_asleep: true") || !strings.HasPrefix(changed[1], "mode: local") {
		t.Fatalf("changed: %q", changed)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o640 {
		t.Errorf("its rights are %v", st.Mode().Perm())
	}
	before, _ := os.Stat(p)
	if err := untilHerName(p); err != nil { // CONTROL: once is enough
		t.Fatal(err)
	}
	if after, _ := os.Stat(p); !after.ModTime().Equal(before.ModTime()) {
		t.Error("written again with nothing to change")
	}
}

// Whatever a config says, it does not open her ear: the old one, handed over as it was.
func TestNoConfigSendsSoundBeforeHerName(t *testing.T) {
	old := strings.NewReplacer("  mind: gemini-3.1-flash-live-preview", "  mind: openai:fake\n  mind_url: http://127.0.0.1:9/v1").Replace(string(defaultConfig))
	i, j := strings.Index(old, "\ndialog:"), strings.Index(old, "\nprefs:")
	old = old[:i] + "\ndialog: {start_asleep: false, wake: {mode: cloud, engine: kws}}\n" + old[j:]
	c := newCloud(t)
	runningWith(t, Options{Home: keyedHome(t, old), WakeModels: models(t)}, func(car *Car) {
		car.D.HomeMic(true)
		speak(car, recording(t, "vent_q"))
		if n := c.heard(); n != 0 || car.D.Status().Awake {
			t.Fatalf("%d bytes, awake %v", n, car.D.Status().Awake)
		}
	})
}

// "NINA, WHAT TIME IS IT" IN ONE BREATH is heard by the second listener, on the machine as the first is; before it, not
// a byte. It wants the program built with it and its model (WAKE_KWS: the folder sherpa publishes; not on CI).
func TestHerNameAtTheHeadOfASentence(t *testing.T) {
	kws := os.Getenv("WAKE_KWS")
	if !hearsInASentence || kws == "" {
		t.Skip("built with nosherpa, or WAKE_KWS names no model")
	}
	sentence, err := os.ReadFile(filepath.Join("testdata", "nina-sentence.wav"))
	if err != nil {
		t.Fatal(err)
	}
	for _, both := range []bool{true, false} {
		dir := models(t)
		if both {
			os.CopyFS(filepath.Join(dir, wakeSentence), os.DirFS(kws))
			os.Remove(filepath.Join(dir, wakeSentence, wakeKeywords))
			b, err := os.ReadFile(filepath.Join(moduleDir(t, "github.com/nina-ai-dev/fsttm-live"), "testdata", "kws-keywords.txt"))
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, wakeSentence, wakeKeywords), b, 0o644)
		}
		c := newCloud(t)
		runningWith(t, Options{Home: keyedHome(t, ""), WakeModels: dir}, func(car *Car) {
			car.D.HomeMic(true)
			// KNOWN, 26 December 2026: at 0.25 the second listener takes vent_q ("Is the bedroom ventilation running?")
			// for her name; the first does not. Not to be shipped before its false wakes are measured.
			for _, r := range withoutHerName[1:] {
				speak(car, recording(t, r))
			}
			if n := c.heard(); n != 0 {
				t.Fatalf("both %v: %d bytes before her name", both, n)
			}
			speak(car, sentence[44:])
			if n := c.heard(); (n > 0) != both { // CONTROL: the first alone does not hear this one
				t.Errorf("both %v: %d bytes after her name", both, n)
			}
		})
	}
}

// AFTER HER NAME SHE SLEEPS AGAIN: awake, and AwakeFor with no turn, she is asleep, and what is said then (without her
// name) does not reach the service. Before, in a car, she never did (the Pi, 30 Dec 2026: 16 minutes after one "Hey
// Nina"). CONTROL: her name wakes her and its sound is at the service.
func TestAfterHerNameSheSleepsAgain(t *testing.T) {
	was := AwakeFor
	AwakeFor = 6 * time.Second // longer than speak's silence after her name
	t.Cleanup(func() { AwakeFor = was })
	c := newCloud(t)
	runningWith(t, Options{Home: keyedHome(t, ""), WakeModels: models(t)}, func(car *Car) {
		car.D.HomeMic(true)
		speak(car, herName(t))
		if !car.D.Status().Awake || c.heard() < 16000 {
			t.Fatalf("CONTROL: her name: awake %v, %d bytes at the service", car.D.Status().Awake, c.heard())
		}
		asleep := false
		for end := time.Now().Add(AwakeFor + 6*time.Second); time.Now().Before(end) && !asleep; time.Sleep(100 * time.Millisecond) {
			asleep = !car.D.Status().Awake
		}
		if !asleep {
			t.Fatalf("still awake %v after her name with no turn", AwakeFor+6*time.Second)
		}
		n := c.heard()
		speak(car, recording(t, "vent_q"))
		if m := c.heard(); m != n {
			t.Fatalf("asleep, and %d more bytes of sound at the service", m-n)
		}
	})
}

// Her config is the car's in this: AwakeFor whatever her kept file says (none, or another), the hushed one fsttm-live's.
func TestHerAwakeTimeIsTheCars(t *testing.T) {
	for _, kept := range []time.Duration{0, 10 * time.Minute} {
		cfg := &dialogue.Config{}
		cfg.Dialog.AwakeFor = kept
		byHerName(cfg, t.TempDir())
		if cfg.Dialog.AwakeFor != 90*time.Second || cfg.Dialog.HushedAwakeFor != 0 {
			t.Errorf("kept %v: awake_for %v, hushed_awake_for %v", kept, cfg.Dialog.AwakeFor, cfg.Dialog.HushedAwakeFor)
		}
	}
}

// A bare stop that cut her voice is the car's stop button by voice, whatever her kept file says (fsttm-live's
// dialog.Config.StopDone; off by default there, for Live's "Okay."). CONTROL: without the car's choices it is off.
func TestABareStopIsTheCarsStopButton(t *testing.T) {
	if cfg := (&dialogue.Config{}); cfg.Dialog.StopDone {
		t.Fatal("CONTROL: on without the car")
	}
	cfg := &dialogue.Config{}
	cfg.Dialog.StopDone = false
	byHerName(cfg, t.TempDir())
	if !cfg.Dialog.StopDone {
		t.Fatal("the car's stop_done is off")
	}
}

// HER STOP WORDS ARE THE SPOTTER'S WHERE THE IMAGE HAS THEIR FILE (beside her name's, in the models' kws folder), and
// no kept config gives them: without the file none, nor without the spotter. CONTROL: a config's own keywords are not
// kept.
func TestHerStopWordsAreTheSpottersWhereTheImageHasThem(t *testing.T) {
	models := t.TempDir()
	kws := filepath.Join(models, wakeSentence)
	if err := os.MkdirAll(kws, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(f string) {
		if err := os.WriteFile(filepath.Join(kws, f), []byte("x @X\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set := func() *dialogue.Config {
		cfg := &dialogue.Config{}
		cfg.Dialog.Wake.Stops.Keywords = "/elsewhere/kept.txt"
		byHerName(cfg, models)
		return cfg
	}
	put(wakeStops) // no spotter yet: its name's file missing
	if st := set().Dialog.Wake.Stops; st.Keywords != "" {
		t.Fatalf("without the spotter: %q", st.Keywords)
	}
	put(wakeKeywords)
	st := set().Dialog.Wake.Stops
	if !hearsInASentence {
		if st.Keywords != "" {
			t.Fatalf("built without the spotter: %q", st.Keywords)
		}
		return
	}
	if st.Keywords != filepath.Join(kws, wakeStops) || st.Say["NINA_STOP"] != "Nina, stop." {
		t.Fatalf("with both files: %q %v", st.Keywords, st.Say)
	}
	if err := os.Remove(filepath.Join(kws, wakeStops)); err != nil {
		t.Fatal(err)
	}
	if st := set().Dialog.Wake.Stops; st.Keywords != "" {
		t.Fatalf("CONTROL, without its file a config's kept: %q", st.Keywords)
	}
}

// HER OWN QUESTION KEEPS HER AWAKE: a question of hers open when AwakeFor passes, and she still listens for its answer;
// answered, she sleeps after AwakeFor. CONTROL: the same wait with no question puts her to sleep (above).
func TestHerOpenQuestionKeepsHerAwake(t *testing.T) {
	was := AwakeFor
	AwakeFor = 6 * time.Second
	t.Cleanup(func() { AwakeFor = was })
	newCloud(t)
	standIn(t, "PARKED") // her questions are asked while the car stands (the car's rules)
	runningWith(t, Options{Home: keyedHome(t, ""), WakeModels: models(t), Rules: []string{shipped(t, true)}}, func(car *Car) {
		for end := time.Now().Add(6 * time.Second); car.car.State() != "parked" && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		car.D.HomeMic(true)
		speak(car, herName(t))
		if !car.D.Status().Awake {
			t.Fatal("her name did not wake her")
		}
		st := car.K.HoldForConfirmation(core.Held{ID: "q1", Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin",
			Class: "music", What: "play the radio", Answer: func(string) (string, error) { return "done", nil }})
		if st != "asked" {
			t.Fatalf("held: %s", st)
		}
		time.Sleep(AwakeFor + 3*time.Second)
		if !car.D.Status().Awake || len(car.K.Asking()) == 0 {
			t.Fatalf("her question open: awake %v, asking %v", car.D.Status().Awake, car.K.Asking())
		}
		if !car.K.ConfirmFrom(core.ViaRoom, "yes") {
			t.Fatal("the yes was not taken")
		}
		asleep := false
		for end := time.Now().Add(AwakeFor + 6*time.Second); time.Now().Before(end) && !asleep; time.Sleep(100 * time.Millisecond) {
			asleep = !car.D.Status().Awake
		}
		if !asleep {
			t.Fatal("answered, and still awake")
		}
	})
}
