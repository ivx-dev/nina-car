package carcore

// Her rules in the car (s-3e1e6e3d step 3): the one plugin whose image is built on the car's director, judged by
// content (carcore/director); every other plugin of rules refused by name, in her log; none accepted, she does not
// start. No fallback: never another target's image, never silently without roles.

import (
	"fmt"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/director"
)

// errNoWorld: an accepted image's rules run in a world; the car's (the cabin world, s-6cc9d47a: its vocabulary and
// the host's adapters) is not built yet, so she does not start on them rather than run them on another world's.
var errNoWorld = fmt.Errorf("her rules need the car's world, which is not built yet (s-6cc9d47a)")

func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// selectRules judges the plugins in roots and says so in her log: rules_refused for each refused (name and reasons),
// rules_accepted for the one taken (name, version, image), rules_none when she does not start for want of one.
func selectRules(L *nlog.Log, roots []string) error {
	e, err := director.Embedded()
	if err != nil {
		L.Append(now(), "sys", "rules_none", "", "", map[string]any{"err": err.Error()}, 1)
		return fmt.Errorf("she does not start: %w", err)
	}
	f, refused, err := director.Select(e, personaDirs(roots))
	for _, r := range refused {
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
