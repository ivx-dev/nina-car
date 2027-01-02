package port

import (
	"context"
	"slices"
	"strings"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// Doable: what her plugins' tools can do just now, each with a thing it can be done to: the deed and the class by her rules'
// words (DeedOf) with the tool's own verb beside them (its name after the plugin's prefix), the thing by its plugin's own name for it. A tool that is about no thing is not among them, nor one whose plugin
// does not answer. Nothing is done: each plugin is asked how it stands.
func (a *Agent) Doable(ctx context.Context) (out []dialoguegate.Doable) {
	a.mu.Lock()
	var lives []*life
	for _, p := range a.plugins {
		if p.live != nil && !slices.Contains(a.off, p.inst.Name) {
			lives = append(lives, p.live)
		}
	}
	a.mu.Unlock()
	if a.cfg.Core == nil {
		return nil
	}
	for _, l := range lives {
		var tools []*Tool
		for _, t := range l.pack.byName {
			if !t.Read && t.Thing != nil {
				tools = append(tools, t)
			}
		}
		if len(tools) == 0 {
			continue
		}
		s, err := l.state(ctx)
		if err != nil {
			continue
		}
		l.declare(s) // which kind each of them is
		for _, t := range tools {
			_, verb, _ := strings.Cut(t.Name, "_")
			for _, thing := range l.pack.ThingKeys(s) {
				if deed, class, ok := l.deedOf(t, map[string]any{string(t.Thing.Name()): thing}); ok {
					out = append(out, dialoguegate.Doable{Tool: t.Name, Deed: deed, Verb: verb, Class: class, Thing: thing})
				}
			}
		}
	}
	return out
}
