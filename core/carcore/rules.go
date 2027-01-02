package carcore

// Her rules in the car (s-3e1e6e3d step 3): the one plugin whose image is built on the car's director, judged by
// content (carcore/director); every other plugin of rules refused by name, in her log; none accepted, she does not
// start. No fallback: never another target's image, never silently without roles.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-core/core"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabinworld"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/director"
)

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

// carDirector: what the car's director is. (A variable for her tests alone, as askCar is: one of rules that are newer than the
// pin is built from their own sources.)
var carDirector = director.Embedded

// selectRules judges the plugins in roots and says so in her log: rules_refused for each refused (name and reasons),
// rules_accepted for the one taken (name, version, image), rules_none when she does not start for want of one.
func selectRules(L *nlog.Log, roots []string) (director.Found, error) {
	e, err := carDirector()
	if err != nil {
		L.Append(now(), "sys", "rules_none", "", "", map[string]any{"err": err.Error()}, 1)
		return director.Found{}, fmt.Errorf("she does not start: %w", err)
	}
	roots, outside := imageOnly(roots)
	f, refused, err := director.Select(e, personaDirs(roots))
	for _, r := range append(outside, refused...) {
		L.Append(now(), "sys", "rules_refused", "", "", map[string]any{"refused": r}, 1)
	}
	if err != nil {
		L.Append(now(), "sys", "rules_none", "", "", map[string]any{"err": err.Error()}, 1)
		return director.Found{}, err
	}
	L.Append(now(), "sys", "rules_accepted", "", "", map[string]any{"name": f.Name, "version": f.Version, "image": f.Hash,
		"director": "car", "narratives": e.Narratives}, 1)
	return f, nil
}

// cabinCatalog makes her catalog under her home for the accepted plugin: its domains (a link to the plugin's own,
// which the image ships and nobody writes) and the cabin's map → the map's path. A link left by another plugin's
// version is put right; anything else in its place is not touched, and she does not start.
func cabinCatalog(root, plugin string) (string, error) {
	if err := os.MkdirAll(filepath.Join(root, "world"), 0o700); err != nil {
		return "", err
	}
	want, link := filepath.Join(plugin, "domains"), filepath.Join(root, "domains")
	switch fi, err := os.Lstat(link); {
	case err != nil:
		if err := os.Symlink(want, link); err != nil {
			return "", err
		}
	case fi.Mode()&os.ModeSymlink == 0:
		return "", fmt.Errorf("%s is not a link to her plugin's domains: left as it is", link)
	default:
		if to, _ := os.Readlink(link); to != want {
			if err := os.Remove(link); err != nil {
				return "", err
			}
			if err := os.Symlink(want, link); err != nil {
				return "", err
			}
		}
	}
	m := filepath.Join(root, "world", cabinworld.MapFile)
	if b, err := os.ReadFile(m); err != nil || string(b) != cabinworld.Map {
		if err := os.WriteFile(m, []byte(cabinworld.Map), 0o600); err != nil {
			return "", err
		}
	}
	return m, nil
}

// shipsUnits: the plugin has its members' manifests beside its image: what her core reads to open the composition
// whole. An image that installs the built image alone has none.
func shipsUnits(plugin string) bool {
	m, _ := filepath.Glob(filepath.Join(plugin, "domains", "*", "domain.yaml"))
	return len(m) > 0
}

// openDirector opens the accepted image's director on her core: from then on a plugin's deed is asked of her rules.
// Its one file beside the image is ontology/port/her.rows, which the car's image ships in the plugin (README, "Her
// rules in the car"); without it she does not start, and the error names it. This is her start on a plugin
// that ships its image without its units' manifests (an image built before the host plan's step 3): her director
// alone, no world, none of her own tools. Said in her log, with what this director answers and why.
func openDirector(L *nlog.Log, k *core.Core, f director.Found) error {
	if err := k.OpenDirector(core.DirectorConfig{Image: f.Image, Ontology: filepath.Join(f.Root, "domains", "ontology")}); err != nil {
		L.Append(now(), "sys", "rules_none", "", "", map[string]any{"name": f.Name, "err": err.Error()}, 1)
		return fmt.Errorf("she does not start on %s v-%s: %w", f.Name, f.Hash, err)
	}
	L.Append(now(), "sys", "rules_director", "", "", map[string]any{"name": f.Name, "image": f.Hash, "answers": "plugins' deeds",
		"world": "none", "why": "the plugin ships no unit's manifest (domains/<member>/domain.yaml): her director alone",
		"car_source": carstate.SourceSM}, 1)
	return nil
}
