package port

import (
	"context"
	"slices"
	"time"

	theia "github.com/perotheia/theia/go"

	core "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivi_core"
)

// A plugin that a person switched off (ivx-hmi: Settings, Plugins): it stays installed, and to her it is not there: none
// of its tools is offered, her prompt has nothing of it, and a call that comes all the same is told that it is off. Who
// keeps that is the car's updater, and IVI Core says it with its list of the plugins (CarPluginsNow, state "off"). She
// asks IVI Core when its address appears, when a plugin's address comes or goes, and when IVI Core's own plugin for her
// says that it changed (it does when the list of those that are off is another). Until it has answered, none is off:
// a plugin that is off has no process, and its tools say so.
const offState = "off"

// screenID: the plugin whose node is IVI Core's own (ivx manifests/addresses.yaml, screen).
const screenID = 18

// How long she waits for the list, and until she asks again after no answer.
const (
	listWait  = time.Second
	listAgain = time.Second
)

// lookOff has the list asked for soon. It never waits.
func (a *Agent) lookOff() {
	select {
	case a.offDue <- struct{}{}:
	default: // it is asked for already, and not yet asked
	}
}

// followOff asks IVI Core each time it is due, until it answers or is gone.
func (a *Agent) followOff(ctx context.Context) error {
	at := theia.Addr{Type: coreType, Instance: a.node.Addr().Instance}
	var again <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-a.offDue:
		case <-again:
		}
		again = nil
		if !a.coreUp.Load() {
			continue // it is due when its address appears
		}
		ref := theia.NewRef("core_port", at)
		c, cancel := context.WithTimeout(ctx, listWait)
		list, err := theia.Call[*core.CarPlugins](c, ref, &core.CarPluginsNow{})
		cancel()
		ref.Close()
		if err != nil {
			again = time.After(listAgain)
			continue
		}
		var off []string
		for _, p := range list.Plugins {
			if p.State == offState {
				off = append(off, p.Name)
			}
		}
		a.switched(off)
	}
}

// switched: these are off now, and no other.
func (a *Agent) switched(off []string) {
	slices.Sort(off)
	a.mu.Lock()
	before := a.off
	if slices.Equal(before, off) {
		a.mu.Unlock()
		return
	}
	a.off = off
	type told struct{ name, line string }
	var lines []told
	for _, p := range a.plugins {
		name := p.inst.Name
		is, was := slices.Contains(off, name), slices.Contains(before, name)
		switch {
		case is && !was:
			lines = append(lines, told{name, p.inst.Title + ": switched off by a person in Settings; it is not to be used or offered"})
		case was && !is && p.live == nil: // when it runs, its own state takes this line's place
			lines = append(lines, told{name, p.inst.Title + ": switched on again; it is not running yet"})
		case was && !is:
			lines = append(lines, told{name, ""})
			p.live.look()
		}
	}
	a.mu.Unlock()
	a.log("switched", map[string]any{"off": off})
	a.do(func() { // after what is under way: an unload says "not running", which is not the word for this
		for _, l := range lines {
			if a.cfg.Know != nil && a.Off(l.name) == slices.Contains(off, l.name) {
				a.cfg.Know("plugin "+l.name, l.line)
			}
		}
		if a.cfg.Switched != nil {
			a.cfg.Switched()
		}
	})
}

// Off: the plugin of this name is installed and switched off.
func (a *Agent) Off(name string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Contains(a.off, name)
}

// Offers: her voice may have this tool now: it is no plugin's, or its plugin is not switched off.
func (a *Agent) Offers(tool string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.byTool[tool]
	return p == nil || !slices.Contains(a.off, p.inst.Name)
}
