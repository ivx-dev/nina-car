package carcore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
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

// The real images (CAR_PERSONALITY, LIVE_PERSONALITY): the car's is accepted and, with no car world yet, she does
// not start on it and says why; Live's refused by name.
func TestTheRealImagesAtHerStart(t *testing.T) {
	car, live := os.Getenv("CAR_PERSONALITY"), os.Getenv("LIVE_PERSONALITY")
	if car == "" || live == "" {
		t.Skip("CAR_PERSONALITY and LIVE_PERSONALITY not set")
	}
	home := startHome(t)
	err := open(t, home, car, live)
	if err == nil || !strings.Contains(err.Error(), "the car's world") {
		t.Fatalf("%v", err)
	}
	s := strings.Join(said(t, home), "\n")
	if !strings.Contains(s, `rules_accepted {"director":"car"`) || !strings.Contains(s, `"name":"personality"`) ||
		!strings.Contains(s, "personality at nina-personality-plugin: not for the car") {
		t.Fatalf("her log:\n%s", s)
	}
	t.Logf("%s", s)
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
