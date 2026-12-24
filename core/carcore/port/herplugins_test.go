package port

import (
	"os"
	"path/filepath"
	"testing"
)

// This repository's plugins/ is what her core is given as -plugins on a desk (Nina Qt): it holds her own four cards
// and nothing else: each says its ledger's id and that its node is hers, so she serves it; none brings anything for
// her port, so she waits for no plugin's process. CONTROL: a name or an id that is not there is not served.
func TestHerOwnPluginsFolderHoldsHerFourAndNothingForHerPort(t *testing.T) {
	root, err := filepath.Abs("../../../plugins")
	if err != nil {
		t.Fatal(err)
	}
	hers := map[string]uint32{"timers": 12, "agenda": 13, "narration": 15, "settings": 16} // ivx manifests/addresses.yaml
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if _, ok := hers[d.Name()]; !ok {
			t.Errorf("plugins/%s is not one of her four: on a desk she would take it for a plugin of the car's", d.Name())
		}
	}
	if len(dirs) != len(hers) {
		t.Errorf("plugins/ has %d folders, want her %d", len(dirs), len(hers))
	}
	for name, id := range hers {
		if !Serves([]string{root}, name, id) {
			t.Errorf("%s (%d) is not served from plugins/: its plugin.yaml does not say id, name and served_by: nina", name, id)
		}
		if Serves([]string{root}, name, id+100) {
			t.Errorf("CONTROL: %s served under an id that is not its own", name)
		}
	}
	if Serves([]string{root}, "radio", 1) {
		t.Error("CONTROL: a plugin that is not there is served")
	}
	if found, why := ReadRecord([]string{root}); len(found) != 0 || len(why) != 0 {
		t.Errorf("something in plugins/ is for her port, or is refused: %v %v", found, why)
	}
}
