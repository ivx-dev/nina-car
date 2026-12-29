package carcore

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/nina-ai-dev/nina-core/core"
)

// installed is a root with the test plugin in it, its prompt.md this text.
func installed(t *testing.T, prompt string) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("cp", "-r", "port/testdata/web-radio", root).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(root, "web-radio/nina/prompt.md"), []byte(prompt), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// What her mind is told of a plugin is read from the installed folder: no plugin process runs here, and not even her
// port is open. CONTROLS: another text in the file is another prompt; an empty root adds nothing.
func TestAnInstalledPluginIsInHerPromptWithNoProcess(t *testing.T) {
	for _, c := range []struct{ name, root, want string }{
		{"installed", installed(t, "The radio has stations. Marked: heron."), "Marked: heron."},
		{"another file", installed(t, "The radio has stations. Marked: osprey."), "Marked: osprey."},
		{"nothing installed", t.TempDir(), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			url, system := systemMind(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			sock := socket(t)
			car, err := Open(ctx, Options{Home: carHome(t, url, ""), Grpc: "unix:" + sock, Plugins: []string{c.root}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := car.D.StartPluginsWatched(ctx); err != nil { // her panel and her dialogue; not car.Run: no port
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- car.D.Run(ctx) }()
			defer func() { cancel(); <-done }()
			cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatal(err)
			}
			defer cc.Close()
			if _, err := panelv1.NewPanelClient(cc).Do(ctx, &panelv1.Action{Action: "type", Arg: "hello"}, grpc.WaitForReady(true)); err != nil {
				t.Fatal(err)
			}
			got := ""
			for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && got == ""; time.Sleep(20 * time.Millisecond) {
				got, _ = system()
			}
			if !strings.Contains(got, "You are Nina") {
				t.Fatalf("her charter is not in it:\n%s", got)
			}
			if strings.Contains(got, "# What is plugged in") != (c.want != "") || !strings.Contains(got, c.want) || strings.Count(got, "Marked:") > 1 {
				t.Errorf("want %q in it:\n%s", c.want, got)
			}
			// with tools comes what every call of one carries, told once (her gate's arguments), before the plugins' parts
			acts, parts := strings.Index(got, "Acts: every call"), strings.Index(got, "# What is plugged in")
			if (acts >= 0) != (c.want != "") || acts > parts || strings.Count(got, "Acts: every call") > 1 {
				t.Errorf("the gate's arguments are explained at %d, the plugins' parts begin at %d:\n%s", acts, parts, got)
			}
			// what she can do is what her tools do, said once, whatever is plugged in, and before the plugins' parts.
			// And her whole system prompt names nothing that is not plugged in: with the radio alone, no weather
			// (she offered it; claudia's mission smoke-chat)
			// a remark is a statement, said once where her acts are explained, and only when she has tools to call
			if remark := strings.Index(got, "is a statement: it asks for nothing"); (remark >= 0) != (c.want != "") ||
				remark >= 0 && (remark < acts || remark > parts) || strings.Count(got, "Call that tool only after they say yes") > 1 {
				t.Errorf("what a remark is: at %d, her acts at %d, the plugins' parts at %d:\n%s", remark, acts, parts, got)
			}
			only := strings.Index(got, "Never offer, suggest or promise a thing that no tool of yours does")
			if only < 0 || strings.Count(got, "# What you can do here") != 1 || parts >= 0 && only > parts {
				t.Errorf("what she can do is her tools': at %d, the plugins' parts at %d:\n%s", only, parts, got)
			}
			for _, word := range []string{"weather", "forecast", "news", "timer", "calendar", "navigation"} {
				if strings.Contains(strings.ToLower(got), word) && !strings.Contains(strings.ToLower(c.want), word) {
					// "timer" is in the protocol's examples (Live's text): known, and said in the specification (8.10)
					if word == "timer" && c.want != "" {
						continue
					}
					t.Errorf("her system prompt names %q, which is not plugged in:\n%s", word, got)
				}
			}
			t.Logf("%d bytes", len(got))
		})
	}
}

// Whoever is here has the plugins' parts. One installed while she is awake is told when she falls asleep, once.
func TestThePluginsPartsGoToWhoeverIsHere(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	d, parts := &fakeDialogue{}, "# What is plugged in\n\nThe radio."
	h := newPersonaHost(d, func() string { return core.Owner }, "You are Nina.", func() string { return parts }, filepath.Join(t.TempDir(), "persona.json"), personaRoots{given: []string{root}}, "Kore")
	h.refresh()
	if d.system != "" {
		t.Fatalf("nothing changed, and she is told anew: %q", d.system)
	}
	if _, err := h.Action("persona", "elio"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.system, parts) || strings.Contains(d.system, "You are Nina.") || d.voice != "Enceladus" {
		t.Fatalf("%q, voice %s", d.system, d.voice)
	}
	parts += "\n\nThe mail."
	h.refresh()
	if !strings.Contains(d.system, "The mail.") || strings.Contains(d.system, "You are Nina.") || d.voice != "Enceladus" { // his voice stays
		t.Fatalf("%q, voice %q", d.system, d.voice)
	}
	d.system = ""
	h.refresh()
	if d.system != "" {
		t.Error("told twice")
	}
	parts, d.fail = "", errors.New("no") // refused: tried again the next time
	h.refresh()
	d.fail = nil
	h.refresh()
	if d.system == "" || strings.Contains(d.system, "plugged in") {
		t.Errorf("%q", d.system)
	}
}
