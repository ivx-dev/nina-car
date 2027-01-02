package port

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nina-ai-dev/nina-core/core"
)

// A routine's step (carcore/routines.go): a plugin's tool called by nobody's word of this moment. What a step may be is
// not judged here: here is what a tool is, whether it can be asked now, and the call, as a standing one.

// Step is a plugin's tool as a routine may hold it.
type Step struct {
	Title       string
	Rules, Verb string // the package of its rules and its verb there; "" the plugin has none (it only reads)
	Read, Asked bool   // it only answers; and is made on the person's question alone
	About       string // the class of hers that a read is about ("" none said)
	Thing       string // the field of its request that says which thing it is about ("" none)
}

// StepOf: the tool of that name of an installed plugin, running or not. false: no installed plugin has it.
func (a *Agent) StepOf(tool string) (Step, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.byTool[tool]
	if p == nil {
		return Step{}, false
	}
	t := p.pack.byName[tool]
	if t == nil {
		return Step{}, false
	}
	s := Step{Title: p.inst.Title, Read: t.Read, Asked: t.Asked, About: t.About}
	if t.Thing != nil {
		s.Thing = string(t.Thing.Name())
	}
	if !t.Read {
		s.Rules, s.Verb = p.inst.Rules(), verbOf(p.pack, t)
	}
	return s, true
}

// TitleOf: an installed plugin's title, by its name or the title itself ("" no plugin of hers is called so).
func (a *Agent) TitleOf(app string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.plugins {
		if strings.EqualFold(p.inst.Name, app) || strings.EqualFold(p.inst.Title, app) {
			return p.inst.Title
		}
	}
	return ""
}

// StepNow: why the tool with those arguments cannot be a step just now ("" it can), as her model is told it: its
// plugin is not installed, is switched off or not running, or the call does not fit its request. Nothing is asked of it.
func (a *Agent) StepNow(tool string, args map[string]any) string {
	a.mu.Lock()
	p := a.byTool[tool]
	live, off := false, false
	if p != nil {
		live, off = p.live != nil, slices.Contains(a.off, p.inst.Name)
	}
	a.mu.Unlock()
	switch {
	case p == nil:
		return fmt.Sprintf("Not done: nothing installed in this car has %s. Say which plugin it needs, and that there is no routine for it.", tool)
	case off:
		return fmt.Sprintf("Not done: %s is switched off in this car. A person switches it on again in Settings, under Plugins. Say so.", p.inst.Title)
	case !live:
		return fmt.Sprintf("Not done: %s is not running at the moment. Say so.", p.inst.Title)
	}
	if _, err := p.pack.Request(p.pack.byName[tool], args); err != nil {
		return fmt.Sprintf("Not done, the step %s does not fit: %v.", tool, err)
	}
	return ""
}

// DoStep makes the call as a routine's step: her director and the plugin's rules are asked as standing, for nobody. A
// plugin that is installed and has not attached yet is waited for, at most so long: she may have started a moment ago,
// with the car, and the step is due since. may is asked once it is there ("" it may), since what a deed is, is known
// from its loaded rules alone.
func (a *Agent) DoStep(ctx context.Context, tool string, args map[string]any, wait time.Duration, may func() string) (status, text string) {
	for until := time.Now().Add(wait); !a.ready(tool) && time.Now().Before(until); {
		select {
		case <-ctx.Done():
			return "failed", "Not done: she was stopped first."
		case <-time.After(stepLook):
		}
	}
	if no := may(); no != "" {
		return "refused", no
	}
	a.mu.Lock()
	if a.stepping == nil {
		a.stepping = map[string]int{}
	}
	a.stepping[tool]++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.stepping[tool]--
		a.mu.Unlock()
	}()
	return a.Call(context.WithValue(ctx, standing{}, true), tool, args)
}

// ofAStep: a deed with this tool is a routine's step now. (Her core carries a deed on a context of its own.)
func (a *Agent) ofAStep(tool string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stepping[tool] > 0
}

// stepLook: how often a plugin that is not there yet is looked for.
const stepLook = 250 * time.Millisecond

// ready: the tool can be called, or waiting would change nothing: not installed, switched off, its rules not taken.
func (a *Agent) ready(tool string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.byTool[tool]
	return p == nil || p.live != nil || p.refused != "" || slices.Contains(a.off, p.inst.Name)
}

type standing struct{}

// asker: whose call it is to her core: a routine's step, or her voice.
func asker(ctx context.Context) string {
	if ctx.Value(standing{}) != nil {
		return core.FromStanding
	}
	return core.FromVoice
}
