package carcore

// Who is here in the car (s-8e88dea6 step 2): Nina, or one of the persona packages installed for the car standing in for
// her a while. A persona package is data only: persona.yaml, persona.md (its character), temperament.yaml, its faces'
// frames; no wake word (the car has no local spotter) and no module. Its character becomes her system prompt with the
// car's own rules under it (standin.md); its voice is a name her voice model speaks; her rules underneath stay her
// default personality's (s-3e1e6e3d), whoever stands in.
//
// The switch is her panel's action `persona NAME` ("" or nina: Nina), the owner's setting: refused to any other
// standing (core.AsksAs: today everyone at her devices is the owner; where she tells people apart, the seat's role). The
// choice is kept under her home and applied again at her start.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/nina-ai-dev/nina-core/prompts"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/personas"
)

//go:embed standin.md
var standinCharter string

// carSlots: the words a persona's character leaves to where it is ({{premises.intro}}…), the car's own. A slot not
// here refuses the persona with its name (a new slot is noticed, never spoken as braces).
var carSlots = map[string]string{
	"premises.intro":     "You're riding along in the car with the people in it.",
	"premises.caring":    "Their attention belongs to the road: keep what you say short, and never ask the driver to read.",
	"premises.practical": "You read the car's state; you never control the car itself.",
}

var slot = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}`)

// PersonaPath: where the owner's choice is kept, under her home.
func PersonaPath(home string) string {
	return filepath.Join(home, ".local", "share", "nina-car", "persona.json")
}

// personaDialogue is what the switch needs of her dialogue (fsttm-live's Dialogue; a fake in a test).
type personaDialogue interface {
	SetPersona(system string, names []string, voice string) error
	SetOthers(names []string)
	Log(kind string, f map[string]any)
}

// kept is the owner's choice and Nina's own voice, kept across her starts.
type kept struct {
	Active string `json:"active,omitempty"` // "" Nina
	// NinaVoice: her voice before anyone stood in ("" her voice model's own), given back when she returns
	NinaVoice string `json:"nina_voice,omitempty"`
}

type personaHost struct {
	mu      sync.Mutex
	reg     *personas.Registry
	d       personaDialogue
	asksAs  func() string
	charter string        // Nina's own charter's text (her config's charter file)
	plugins func() string // what the installed plugins add to whoever is here (port.Agent.Prompt); nil: none
	system  string        // what she was last given
	path    string
	k       kept
}

// personaDirs: each folder given, or each folder inside it (a root of installed packages); only those with a
// plugin.yaml, which the registry then takes when its kind is persona.
func personaDirs(roots []string) []string {
	var out []string
	for _, r := range roots {
		if r == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(r, "plugin.yaml")); err == nil {
			out = append(out, r)
			continue
		}
		es, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range es {
			if p := filepath.Join(r, e.Name()); e.IsDir() {
				if _, err := os.Stat(filepath.Join(p, "plugin.yaml")); err == nil {
					out = append(out, p)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func newPersonaHost(d personaDialogue, asksAs func() string, charter string, plugins func() string, path string, roots []string, ninaVoice string) *personaHost {
	nina := &personas.Bundle{Manifest: personas.Manifest{Name: "nina", Said: "Nina", Names: []string{"Nina"}}}
	h := &personaHost{reg: personas.NewRegistry(nina, personaDirs(roots)), d: d, asksAs: asksAs, charter: charter, plugins: plugins, path: path}
	h.system = withPlugins(charter, plugins)
	h.k.NinaVoice = ninaVoice
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &h.k)
	}
	for _, e := range h.reg.Errors {
		d.Log("persona_error", map[string]any{"err": e})
	}
	return h
}

// systemFor: the system prompt of who is here: Nina's charter as it is; a stand-in's character, its slots filled with
// the car's words, the car's rules under it. Then, for either, what is plugged in.
func (h *personaHost) systemFor(b *personas.Bundle) (string, error) {
	if !b.StandsIn {
		return withPlugins(h.charter, h.plugins), nil
	}
	var missing []string
	ch := slot.ReplaceAllStringFunc(b.CharacterMD, func(m string) string {
		name := slot.FindStringSubmatch(m)[1]
		if w, ok := carSlots[name]; ok {
			return w
		}
		missing = append(missing, name)
		return m
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("%s's character leaves %s to where it is, and the car has no words for it", b.Said, strings.Join(missing, ", "))
	}
	return withPlugins(strings.Replace(standinCharter, "{{character}}", strings.TrimSpace(ch), 1), h.plugins), nil
}

// onlyHerTools: what she can do in the car is what her tools do. Without it her model offers what an assistant
// usually has: on a rig with the radio alone she offered "to tell you about the weather", which nothing in her charter
// or in a plugin's part names (claudia's mission smoke-chat, 1 of 3; s-1b002603 steps/live-scenarios.md, row 6).
// It names no such thing itself: a word here is a word she may say.
const onlyHerTools = "# What you can do here\n\nBeyond talking with the person, you can do in the car what your tools do, and nothing else. " +
	"With no tool you only talk. Never offer, suggest or promise a thing that no tool of yours does, not even as an example of what you could do. " +
	"Asked what you can do, name only what your tools do. Asked for a thing that none of them does, say in a few words that nothing in the car does that yet."

// aRemark: a remark about the car or the way is a statement, and she asks before she acts on one. The protocol's text
// says of a statement "start, set or change nothing they did not ask for"; her model still named a remark a request
// and quoted it, so nothing held it: the radio began unasked for "It is so quiet in here." (claudia, her real model:
// 1 of 20 on 24 December, 1 of 11 before). ivx-controller's order on s-9421bfa0: one sentence, counted on the same
// twenty, and out again if it costs the radio's 40 of 40. Its examples are not the counted sentences, and name
// nothing a plugin does. NOT COUNTED YET.
const aRemark = "A remark about how it is in the car or on the way (\"this is a long road\", \"not much going on in here\") is a statement: " +
	"it asks for nothing. Answer it in words; you may offer one thing that a tool of yours does. Call that tool only after they say yes to your offer."

func withPlugins(system string, plugins func() string) string {
	system = strings.TrimRight(system, "\n") + "\n\n" + onlyHerTools + "\n"
	if plugins != nil {
		if p := plugins(); p != "" { // with tools comes what every call of one carries: her gate's arguments (Acts)
			return system + "\n" + prompts.Acts() + "\n" + aRemark + "\n\n" + p + "\n"
		}
	}
	return system
}

// refresh gives whoever is here the parts of the plugins as they are installed now. It ends her conversation, so it is
// for the moment she fell asleep; with nothing changed it does nothing.
func (h *personaHost) refresh() {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, err := h.reg.Get(h.k.Active)
	if err != nil {
		return // who is here was taken away: said when she next starts
	}
	system, err := h.systemFor(b)
	if err == nil && system == h.system {
		return
	}
	if err == nil {
		err = h.d.SetPersona(system, b.Names, "") // her voice stays
	}
	if err != nil {
		h.d.Log("persona_error", map[string]any{"name": b.Name, "err": "the plugins' parts: " + err.Error()})
		return
	}
	h.system = system
	h.d.Log("plugins_told", map[string]any{"bytes": len(system)})
}

// apply makes b who is here; the others' names are not hers to answer to.
func (h *personaHost) apply(b *personas.Bundle) error {
	system, err := h.systemFor(b)
	if err != nil {
		return err
	}
	voice := b.Voice.Default
	if !b.StandsIn {
		voice = h.k.NinaVoice
	}
	if err := h.d.SetPersona(system, b.Names, voice); err != nil {
		return err
	}
	h.system = system
	var others []string
	for _, o := range h.reg.List() {
		if o.Name != b.Name {
			others = append(others, o.Names...)
		}
	}
	h.d.SetOthers(others)
	return nil
}

// start applies the kept choice (one that no longer loads: Nina, said in her log) and publishes who can be here.
func (h *personaHost) start() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.k.Active != "" {
		b, err := h.reg.Get(h.k.Active)
		if err == nil {
			err = h.apply(b)
		}
		if err != nil {
			h.d.Log("persona_error", map[string]any{"name": h.k.Active, "err": err.Error(), "instead": "nina"})
			h.k.Active = ""
		}
	}
	h.publish()
}

// Action takes her panel's `persona NAME`; any other action is not its own.
func (h *personaHost) Action(action, arg string) (bool, error) {
	if action != "persona" {
		return false, nil
	}
	if who := h.asksAs(); who != core.Owner {
		return true, fmt.Errorf("who is here is the owner's choice (asked as %s)", who)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	b, err := h.reg.Get(strings.TrimSpace(arg))
	if err != nil {
		return true, err
	}
	if err := h.apply(b); err != nil {
		return true, err
	}
	h.k.Active = ""
	if b.StandsIn {
		h.k.Active = b.Name
	}
	if err := h.save(); err != nil {
		h.d.Log("persona_error", map[string]any{"name": b.Name, "err": "not kept: " + err.Error()})
	}
	h.d.Log("persona_here", map[string]any{"name": b.Name, "said": b.Said, "stands_in": b.StandsIn})
	h.publish()
	return true, nil
}

func (h *personaHost) save() error {
	b, err := json.Marshal(h.k)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}
	tmp := h.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, h.path)
}

// tell: who can be here, said again (her panel has started since: Car.Run).
func (h *personaHost) tell() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.publish()
}

// publish: who can be here and who is (her log's sticky kind personas): for each, its names, its voice, and the
// folder of its face's frames as it wears it in the car ("" Nina: her view's own faces).
func (h *personaHost) publish() {
	var list []map[string]any
	for _, b := range h.reg.List() {
		e := map[string]any{"name": b.Name, "said": b.Said, "stands_in": b.StandsIn,
			"here": b.Name == h.k.Active || (h.k.Active == "" && !b.StandsIn)}
		if b.StandsIn {
			e["voice"], e["credit"] = b.Voice.Default, b.Credit
			e["face"] = b.FaceOf(b.DefaultAttire("car"))
		}
		list = append(list, e)
	}
	h.d.Log("personas", map[string]any{"personas": list})
}
