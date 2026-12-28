package port

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	theia "github.com/perotheia/theia/go"
)

func plugged(t *testing.T, root, name string, id int, forHer bool) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	y := "name: " + name + "\nid: " + strconv.Itoa(id) + "\nversion: 0.2.0\n"
	if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	if forHer {
		if err := os.MkdirAll(filepath.Join(dir, "nina"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// The record: an installed plugin with nothing for her is named; one with a part for her, or nobody's id, is not;
// the image's name wins over an installed one of the same name.
func TestNothingForHer(t *testing.T) {
	image, installed := t.TempDir(), t.TempDir()
	plugged(t, image, "videos", 20, false)
	plugged(t, image, "weather", 21, true)
	plugged(t, installed, "videos", 30, false) // stands in for nothing: the image's videos is the one
	plugged(t, installed, "navigation", 22, false)
	roots := []string{image, installed}
	for _, c := range []struct {
		id   uint32
		want string
	}{{20, "videos"}, {22, "navigation"}, {21, ""}, {30, ""}, {77, ""}} {
		if got := NothingForHer(roots, c.id); got != c.want {
			t.Errorf("id %d: %q, want %q", c.id, got, c.want)
		}
	}
}

// seen: the addresses of installed plugins without a part for her are no "unknown" rows, at each start of them; an
// address nobody's is said (CONTROL), once each time it comes.
func TestSeenPassesOverPluginsWithNothingForHer(t *testing.T) {
	base := uint32(9100)
	a, logged := herProcess(t, base)
	root := t.TempDir()
	a.cfg.Plugins = []string{root}
	for i, n := range []string{"videos", "navigation", "google", "phone", "android-auto"} {
		plugged(t, root, n, 40+i, false)
	}
	for start := 0; start < 3; start++ { // three starts of each
		for i := 0; i < 5; i++ {
			a.seen(theia.Addr{Type: pluginType, Instance: base + 40 + uint32(i)}, true)
			a.seen(theia.Addr{Type: pluginType, Instance: base + 40 + uint32(i)}, false)
		}
	}
	a.seen(theia.Addr{Type: pluginType, Instance: base + 99}, true) // CONTROL: nobody's
	a.seen(theia.Addr{Type: pluginType, Instance: base + 99}, false)
	a.seen(theia.Addr{Type: pluginType, Instance: base + 99}, true)
	unknown := 0
	for _, l := range logged() {
		if strings.HasPrefix(l, "plugin_unknown") {
			unknown++
		}
	}
	if unknown != 2 {
		t.Fatalf("%d unknown rows, want 2 (the control's two comings):\n%s", unknown, strings.Join(logged(), "\n"))
	}
	a.mu.Lock()
	late := a.late[40] + a.late[99]
	a.mu.Unlock()
	if late != 2 {
		t.Errorf("looked at again: %d, want 2 (the control's, none for videos)", late)
	}
}
