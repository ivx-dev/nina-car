package carcore

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// startHome: a car home with her config written (her mind never reached: these starts stop before it).
func startHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	os.MkdirAll(filepath.Dir(ConfigPath(home)), 0o700)
	cfg := strings.Replace(string(defaultConfig), "  mind: gemini-3.1-flash-live-preview", "  mind: openai:fake\n  mind_url: http://127.0.0.1:9/v1", 1)
	if err := os.WriteFile(ConfigPath(home), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// said: her log's sys events of the rules, kind → data, in order.
func said(t *testing.T, home string) []string {
	t.Helper()
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var out []string
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		if strings.HasPrefix(e.Kind, "rules_") {
			out = append(out, e.Kind+" "+string(e.Data))
		}
		return nil
	}, "sys")
	return out
}

func rulesPlugin(t *testing.T, root, name, targets string) {
	t.Helper()
	d := filepath.Join(root, name)
	os.MkdirAll(filepath.Join(d, "domains"), 0o755)
	os.WriteFile(filepath.Join(d, "plugin.yaml"), []byte("name: "+name+"\nversion: 0.1.0\nkind: knowledge\ntargets: "+targets+
		"\nskill:\n  composition: domains/composition.yaml\n"), 0o644)
}

func open(t *testing.T, home string, rules ...string) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d, err := os.MkdirTemp("/tmp", "ncr") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + filepath.Join(d, "core.sock"), Rules: rules})
	if err == nil { // Run closes what Open opened when its context ends
		done := make(chan error, 1)
		go func() { done <- car.Run(ctx) }()
		cancel()
		<-done
	}
	return err
}

// With rules given and none built on the car's director she does not start, and her log names each refusal.
func TestNoAcceptableRulesSheDoesNotStart(t *testing.T) {
	home, root := startHome(t), t.TempDir()
	rulesPlugin(t, root, "personality-live", "[host, android]")
	err := open(t, home, root)
	if err == nil || !strings.Contains(err.Error(), "does not start") || !strings.Contains(err.Error(), "personality-live") {
		t.Fatalf("started, or not in words: %v", err)
	}
	s := strings.Join(said(t, home), "\n")
	if !strings.Contains(s, "rules_refused") || !strings.Contains(s, "personality-live: not for the car") || !strings.Contains(s, "rules_none") {
		t.Fatalf("her log:\n%s", s)
	}
	if err := open(t, startHome(t), t.TempDir()); err == nil || !strings.Contains(err.Error(), "none installed") {
		t.Fatalf("nothing installed: %v", err)
	}
}

// CONTROL: no rules given, she starts as in 5b, and her log says nothing of rules.
func TestNoRulesGivenSheStartsAsBefore(t *testing.T) {
	home := startHome(t)
	if err := open(t, home); err != nil {
		t.Fatal(err)
	}
	if s := said(t, home); len(s) != 0 {
		t.Fatalf("her log: %v", s)
	}
}

// shipped: the car's personality as its image installs it: the plugin's file and its domains whole (the units'
// manifests, which her core reads when it opens the composition, and the built image), and of her ontology the one
// file her director's host reads (rows false: without it). Her ontology itself is not shipped: it is a link in the
// plugin's repository, and compiled into the image.
func shipped(t *testing.T, rows bool) string {
	t.Helper()
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	d := filepath.Join(t.TempDir(), "nina-car-personality-plugin")
	files := []string{"plugin.yaml", "domains/ontology/port/her.rows", "domains/ontology/" + readings.File}
	es, err := os.ReadDir(filepath.Join(car, "domains"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if e.Name() != "ontology" {
			files = append(files, "domains/"+e.Name())
		}
	}
	for _, p := range files {
		if !rows && strings.HasSuffix(p, "her.rows") {
			continue
		}
		from, to := filepath.Join(car, p), filepath.Join(d, p)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("cp", "-rL", from, to).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s (is nina-narratives beside the plugin?)", p, err, out)
		}
	}
	return d
}

// running: her core started on rules, run for some of its beats while f looks, and ended.
func running(t *testing.T, home string, rules []string, f func(*core.Core)) {
	t.Helper()
	runningCar(t, home, rules, func(c *Car) { f(c.K) })
}

func runningCar(t *testing.T, home string, rules []string, f func(*Car)) {
	t.Helper()
	runningWith(t, Options{Home: home, Rules: rules}, f)
}

// herAddress: her port to the plugins has one address on a machine, and carcore's tests run in several processes at once
// (ci/shards.sh): a core with plugins waits here until no other test's has it. → to be called when this one has ended.
func herAddress(t *testing.T) (free func()) {
	t.Helper()
	f, err := os.OpenFile(fmt.Sprintf("/tmp/nina-car-tests-address-%d", os.Getuid()), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { f.Close() }
}

// runningWith: her car core with these options (its panel's socket is the test's), for two of her beats and f.
func runningWith(t *testing.T, o Options, f func(*Car)) {
	t.Helper()
	if len(o.Plugins) > 0 {
		defer herAddress(t)()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d, err := os.MkdirTemp("/tmp", "ncr") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	o.Grpc = "unix:" + filepath.Join(d, "core.sock")
	car, err := Open(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	time.Sleep(2200 * time.Millisecond) // two of her core's beats
	f(car)
	select {
	case err := <-done:
		t.Fatalf("she ended by herself: %v", err)
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("her end: %v", err)
	}
}

func judged(k *core.Core, deed, class string) (bool, string) {
	done, why := k.JudgeDeed("web-radio", "radio", deed, class)
	if done != nil {
		done(true)
	}
	return done != nil, why
}

// The real car image: she starts on it, and a plugin's deed is asked of its director; Live's, when it is given too
// (LIVE_PERSONALITY), is refused by name. Her log says what her director answers, and where the car's state is read.
func TestTheRealImagesAtHerStart(t *testing.T) {
	home, rules := startHome(t), []string{shipped(t, true)}
	live := os.Getenv("LIVE_PERSONALITY")
	if live != "" {
		rules = append(rules, live)
	}
	running(t, home, rules, func(k *core.Core) {
		if ok, why := judged(k, "begin", "music"); !ok {
			t.Errorf("music: %q", why)
		}
		if ok, why := judged(k, "begin", "meeting"); ok || strings.Contains(why, "not running") {
			t.Errorf("a meeting is not hers to begin: %v %q", ok, why)
		}
	})
	s := strings.Join(said(t, home), "\n")
	for _, want := range []string{`rules_accepted {"director":"car"`, `"name":"personality"`, "rules_director", `"car_source":"sm"`} {
		if !strings.Contains(s, want) {
			t.Errorf("her log has no %s:\n%s", want, s)
		}
	}
	if live != "" && !strings.Contains(s, "personality at nina-personality-plugin: not for the car") {
		t.Errorf("Live's is not refused by name:\n%s", s)
	}
}

// Shipped without the one file of her ontology her director's host reads, she does not start, and it is named.
func TestWithoutHerRowsSheDoesNotStart(t *testing.T) {
	home := startHome(t)
	err := open(t, home, shipped(t, false))
	if err == nil || !strings.Contains(err.Error(), "does not start") || !strings.Contains(err.Error(), "her.rows") {
		t.Fatalf("%v", err)
	}
	if s := strings.Join(said(t, home), "\n"); !strings.Contains(s, "rules_none") || strings.Contains(s, "rules_director") {
		t.Fatalf("her log:\n%s", s)
	}
}

// Started with no rules, no deed is done: nobody would be asked. CONTROL: TestTheRealImagesAtHerStart.
func TestWithNoRulesNoDeedIsDone(t *testing.T) {
	running(t, startHome(t), nil, func(k *core.Core) {
		if ok, why := judged(k, "begin", "music"); ok || !strings.Contains(why, "not running") {
			t.Errorf("admitted %v with nobody asked: %q", ok, why)
		}
	})
}

// An installed plugin never carries her rules (revisor, s-95a9fc30): a rules root in the installed plugins' directory
// is refused whole, by its path, and none of its plugins is read, so an install of another name can neither make two
// nor replace who she is. A link into it counts as it. CONTROL: the same plugin in an image's root is judged.
func TestAnInstalledPluginNeverCarriesHerRules(t *testing.T) {
	inst := t.TempDir()
	old := installedRoot
	installedRoot = inst
	defer func() { installedRoot = old }()
	image := t.TempDir()
	rulesPlugin(t, image, "personality-live", "[host, android]")
	rulesPlugin(t, inst, "personality-installed", "[ivx]")
	link := filepath.Join(t.TempDir(), "via-link")
	if err := os.Symlink(inst, link); err != nil {
		t.Fatal(err)
	}
	for _, roots := range [][]string{{image, inst}, {image, link}, {image, filepath.Join(inst, "personality-installed")}} {
		home := startHome(t)
		err := open(t, home, roots...)
		if err == nil || !strings.Contains(err.Error(), "does not start") || strings.Contains(err.Error(), "personality-installed") {
			t.Fatalf("roots %v: %v", roots, err)
		}
		s := strings.Join(said(t, home), "\n")
		if !strings.Contains(s, "installed plugins never carry her rules") || strings.Contains(s, `"refused":"personality-installed:`) ||
			!strings.Contains(s, "personality-live: not for the car") {
			t.Fatalf("roots %v, her log:\n%s", roots, s)
		}
	}
	// CONTROL: in an image's root the same plugin is judged (and refused for its own reasons, not for where it is).
	home := startHome(t)
	other := t.TempDir()
	rulesPlugin(t, other, "personality-installed", "[ivx]")
	open(t, home, other)
	if s := strings.Join(said(t, home), "\n"); !strings.Contains(s, `"refused":"personality-installed:`) || strings.Contains(s, "installed plugins never") {
		t.Fatalf("an image's root, her log:\n%s", s)
	}
}

// With the real car image (CAR_PERSONALITY), installed it is not taken: she does not start for want of one in the
// image's root. CONTROL: TestTheRealImagesAtHerStart, the same image accepted from an image's root.
func TestTheRealCarImageInstalledIsNotTaken(t *testing.T) {
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	old := installedRoot
	installedRoot = filepath.Dir(car)
	defer func() { installedRoot = old }()
	home := startHome(t)
	err := open(t, home, car)
	s := strings.Join(said(t, home), "\n")
	if err == nil || strings.Contains(s, "rules_accepted") || !strings.Contains(s, "installed plugins never carry her rules") {
		t.Fatalf("%v; her log:\n%s", err, s)
	}
}
