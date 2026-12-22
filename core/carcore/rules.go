package carcore

// Her rules in the car (s-3e1e6e3d step 3): the one plugin whose image is built on the car's director, judged by
// content (carcore/director); every other plugin of rules refused by name, in her log; none accepted, she does not
// start. No fallback: never another target's image, never silently without roles.

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/director"
)

// errNoWorld: an accepted image's rules run in a world; the car's (the cabin world, s-6cc9d47a: its vocabulary and
// the host's adapters) is not built yet, so she does not start on them rather than run them on another world's.
var errNoWorld = fmt.Errorf("her rules need the car's world, which is not built yet (s-6cc9d47a)")

// installedRoot is where a development image installs plugins from the marketplace (IVX-HMI §19.1). Her rules come
// from the image's own plugins only: an installed plugin of another name carrying a personality's rules would make
// two, so she would not start, or, taken, it would replace who she is (revisor, s-95a9fc30, notes/rules-image-layout.md).
// A rules root at or under it is refused whole, before any plugin in it is read. A variable for the tests.
var installedRoot = "/var/lib/ivx/plugins"

// imageOnly keeps the roots outside the installed root, and says which it left out, links resolved.
func imageOnly(roots []string) (kept, refused []string) {
	inst := resolved(installedRoot)
	for _, r := range roots {
		if r == "" {
			continue
		}
		if p := resolved(r); p == inst || strings.HasPrefix(p, inst+string(filepath.Separator)) {
			refused = append(refused, r+": installed plugins never carry her rules, only the image's")
			continue
		}
		kept = append(kept, r)
	}
	return kept, refused
}

func resolved(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		a = p
	}
	if r, err := filepath.EvalSymlinks(a); err == nil {
		return r
	}
	return filepath.Clean(a)
}

func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// selectRules judges the plugins in roots and says so in her log: rules_refused for each refused (name and reasons),
// rules_accepted for the one taken (name, version, image), rules_none when she does not start for want of one.
func selectRules(L *nlog.Log, roots []string) error {
	e, err := director.Embedded()
	if err != nil {
		L.Append(now(), "sys", "rules_none", "", "", map[string]any{"err": err.Error()}, 1)
		return fmt.Errorf("she does not start: %w", err)
	}
	roots, outside := imageOnly(roots)
	f, refused, err := director.Select(e, personaDirs(roots))
	for _, r := range append(outside, refused...) {
		L.Append(now(), "sys", "rules_refused", "", "", map[string]any{"refused": r}, 1)
	}
	if err != nil {
		L.Append(now(), "sys", "rules_none", "", "", map[string]any{"err": err.Error()}, 1)
		return err
	}
	L.Append(now(), "sys", "rules_accepted", "", "", map[string]any{"name": f.Name, "version": f.Version, "image": f.Hash,
		"director": "car", "narratives": e.Narratives}, 1)
	L.Append(now(), "sys", "rules_none", "", "", map[string]any{"name": f.Name, "err": errNoWorld.Error()}, 1)
	return fmt.Errorf("she does not start on %s v-%s: %w", f.Name, f.Hash, errNoWorld)
}
