package carcore

// Who is here in the car (s-8e88dea6 step 2): Nina, or one of the persona packages installed for the car standing in for
// her a while. A persona is Nina Live's own, as nina-plugins has it (its folder personas/, each a persona-NAME), read as
// it is: persona.yaml, persona.md (its character), temperament.yaml, its faces' frames, and its wake word; no module.
// No name of one is in the car's code: a persona added in Nina Live is here with the next nina-plugins the car takes
// (TestEveryPersonaOfNinaLiveIsOneOfTheCars, PIN_NINA_PLUGINS). Its character becomes her system prompt with the
// car's own rules under it (standin.md); its voice is a name her voice model speaks; her rules underneath stay her
// default personality's (s-3e1e6e3d), whoever stands in.
//
// The switch is her panel's action `persona NAME` ("" or nina: Nina), the owner's setting: refused to any other
// standing (core.AsksAs: today everyone at her devices is the owner; where she tells people apart, the seat's role). The
// choice is kept under her home and applied again at her start.
//
// Each one's own choices (ivx-controller's orders for her core: "personas' voice, hold, attire"), the owner's too and
// kept with who is here: `persona_voice NAME VOICE` (one of her voice model's voices; none: a stand-in's own, Nina's
// the model's own), at once for who is here; `persona_attire NAME ATTIRE` (one of the package's attires; none: the one
// it wears in a car), which is the folder of its face's frames her view is told. The names and the event's parts are
// those Nina Live's persona card sends and reads (ivx-hmi plugins/settings), written here anew on nina-core's
// personas.
//
// `persona_hold NAME MOOD` (one of its moods held; none: it follows its days) ONLY WHERE HER MOODS RUN (moods.go:
// her temperament's file given; a car as it ships has none): there a stand-in's own temperament runs while it stands
// in and its hold with it (nina-core core/standin.go, claudia's, 25 December 2026: before it a held mood was kept and
// shown in Nina Live and applied by nothing), kept for it and back when it comes again. Nina's own hold is her look
// (her core's setting, one road): it is hers whoever is here, and nothing a stand-in does touches it. Where her
// moods do not run the action is not the switch's own and the page's row stays away: no switch that does nothing.

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/nina-ai-dev/nina-core/prompts"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-core/core"
	temperaments "github.com/nina-ai-dev/nina-core/persona"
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
	SetVoiceName(voice string) error
	SetOthers(names []string)
	SetWakeWord(model, label string, threshold float64) error // model "": her config's own
	Log(kind string, f map[string]any)
}

// choice is what the owner chose for one stand-in ("" each: its own).
type choice struct {
	Voice  string `json:"voice,omitempty"`
	Attire string `json:"attire,omitempty"`
	Hold   string `json:"hold,omitempty"` // one of its moods held ("" it follows its days)
}

// personaMoods is what the switch needs of her core's temperaments (nina-core core/standin.go; a fake in a test).
type personaMoods interface {
	StandIn(name, path string) error
	HoldMood(name, mood string) error
	HeldMood(name string) string
}

// kept is the owner's choice and Nina's own voice, kept across her starts.
type kept struct {
	Active string `json:"active,omitempty"` // "" Nina
	// NinaVoice: her voice before anyone stood in ("" her voice model's own), given back when she returns
	NinaVoice string `json:"nina_voice,omitempty"`
	// Choices: each stand-in's voice and attire as the owner chose them, by its name
	Choices map[string]choice `json:"choices,omitempty"`
}

// voiceOf: the voice b speaks in: Nina's own; a stand-in's as chosen for it, else its package's.
func (h *personaHost) voiceOf(b *personas.Bundle) string {
	if !b.StandsIn {
		return h.k.NinaVoice
	}
	if v := h.k.Choices[b.Name].Voice; v != "" {
		return v
	}
	return b.Voice.Default
}

// attireOf: the attire b wears in the car: the one chosen for it while its package still has it, else the one a car
// gets ("" none).
func (h *personaHost) attireOf(b *personas.Bundle) string {
	if a := h.k.Choices[b.Name].Attire; a != "" && oneOf(b.AttireNames(), a) {
		return a
	}
	return b.DefaultAttire("car")
}

// here: b is who is here now.
func (h *personaHost) here(b *personas.Bundle) bool {
	return b.Name == h.k.Active || (h.k.Active == "" && !b.StandsIn)
}

func oneOf(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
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
	// moods: her core's temperaments, where her moods run (nil: they do not; a held mood is nobody's here), and
	// ninaMoods: Nina's own moods there (her temperament file's), to choose a hold among
	moods     personaMoods
	ninaMoods []string
}

// runMoods: her moods run in this car (carcore.Open, where her temperament's file holds): a stand-in's temperament
// runs while it stands in, and a mood can be held. temperament: Nina's file.
func (h *personaHost) runMoods(m personaMoods, temperament string) {
	h.moods = m
	if c, err := temperaments.Load(temperament); err == nil {
		h.ninaMoods = c.MoodNames()
	}
}

// moodsOf: the moods b has to hold one of: Nina's own; a stand-in's temperament's (nil: none that loads).
func (h *personaHost) moodsOf(b *personas.Bundle) []string {
	if !b.StandsIn {
		return h.ninaMoods
	}
	if b.TempPath == "" {
		return nil
	}
	c, err := temperaments.Load(b.TempPath)
	if err != nil {
		return nil
	}
	return c.MoodNames()
}

// temper: whose temperament runs now that b is here, where her moods run: a stand-in's own, with the hold kept for
// it; Nina's own again when she is back, her look as her settings have it. One that does not load is said in her log
// and Nina's moods run meanwhile: who is here does not depend on it.
func (h *personaHost) temper(b *personas.Bundle) {
	if h.moods == nil {
		return
	}
	name, path := "", ""
	if b.StandsIn {
		name, path = b.Name, b.TempPath
	}
	err := h.moods.StandIn(name, path)
	if err == nil && name != "" && path != "" {
		err = h.moods.HoldMood(name, h.k.Choices[name].Hold)
	}
	if err != nil {
		h.d.Log("persona_error", map[string]any{"name": b.Name, "err": "its temperament: " + err.Error()})
		_ = h.moods.StandIn("", "")
	}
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
	h.k.NinaVoice = ninaVoice // her voice as her prefs hold it: hers, as long as nobody has stood in yet
	if b, err := os.ReadFile(path); err == nil {
		// once kept, the kept is hers, also an empty nina_voice (her voice model's own, left out of the file): her prefs
		// then hold the voice of whoever was here last, at a start with a stand-in here a stand-in's (claudia's look in
		// her guest of 2c6d464/e5941dc: Nina came back in her stand-in's voice, and kept it)
		var k kept
		if json.Unmarshal(b, &k) == nil {
			h.k = k
		}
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

// notHersToSwitch: two things her model filled in by itself in a guest, both false (claudia's NC-P14, 25 December 2026):
// "turn your voice off" called her timers' tool, was refused, and she said "Okay, I'll be quiet now" with her voice on;
// and she said "while you're driving" in a parked car. No tool of hers switches her voice or her microphone yet, and
// the car's state goes to her rules and never to her model: the charter's line about a moving car was all it had.
// Here and not in the charter: that file is written once, so an updated car would keep the old one. NOT COUNTED YET.
const notHersToSwitch = "Your own voice and microphone are switched by hand, with the keys \"voice\" and \"mic\" on your panel. No tool of yours switches them. " +
	"Asked to turn your voice or your microphone on or off, call no tool and say which key does it; never say that you are quiet, off or on again because of it.\n\n" +
	"You are not told whether the car is parked or moving. Never say that it is, nor that the person is driving, unless a tool's answer says so. Keep what you ask of them easy for a driver, and do not give driving as the reason."

// aRemark: a remark about the car or the way is a statement, and she asks before she acts on one. The protocol's text
// says of a statement "start, set or change nothing they did not ask for"; her model still named a remark a request
// and quoted it, so nothing held it: the radio began unasked for "It is so quiet in here." (claudia, her real model:
// 1 of 20 on 24 December, 1 of 11 before). ivx-controller's order on s-9421bfa0: one sentence, counted on the same
// twenty, and out again if it costs the radio's 40 of 40. Its examples are not the counted sentences, and name
// nothing a plugin does. NOT COUNTED YET.
const aRemark = "A remark about how it is in the car or on the way (\"this is a long road\", \"not much going on in here\") is a statement: " +
	"it asks for nothing. Answer it in words; you may offer one thing that a tool of yours does. Call that tool only after they say yes to your offer."

func withPlugins(system string, plugins func() string) string {
	system = strings.TrimRight(system, "\n") + "\n\n" + onlyHerTools + "\n\n" + notHersToSwitch + "\n"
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
	voice := h.voiceOf(b)
	if err := h.d.SetPersona(system, b.Names, voice); err != nil {
		return err
	}
	// To the dialogue an empty voice is the voice as it is (fsttm-live SetPersona); here it is her voice model's own:
	// said so, or Nina comes back in the voice of whoever stood in before her (claudia's look in her guest of image
	// 20261225070006, after 287d88e: her kept voice right, her voice still the stand-in's)
	if voice == "" {
		if err := h.d.SetVoiceName(""); err != nil {
			return err
		}
	}
	h.system = system
	var others []string
	for _, o := range h.reg.List() {
		if o.Name != b.Name {
			others = append(others, o.Names...)
		}
	}
	h.d.SetOthers(others)
	h.wake(b)
	h.temper(b)
	return nil
}

// wake: the name she is woken by in the car itself is that of who is here (wake.go: before it nothing she hears leaves
// the car, so one whose name nothing listens for could be woken by hand alone). Nina's is her config's. A stand-in with
// no word of its own, or one that does not load: Nina's again, said in her log; who is here does not depend on it.
func (h *personaHost) wake(b *personas.Bundle) {
	var err error
	if b.StandsIn {
		if w := b.WakeWord; w == nil {
			err = errors.New("none in its package")
		} else if err = h.d.SetWakeWord(w.Model, strings.ToUpper(b.Name), w.Threshold); err == nil {
			return
		}
		h.d.Log("persona_error", map[string]any{"name": b.Name, "err": "its wake word: " + err.Error(), "instead": "Nina's"})
	}
	if err := h.d.SetWakeWord("", "", 0); err != nil {
		h.d.Log("persona_error", map[string]any{"name": "nina", "err": "her wake word: " + err.Error()})
	}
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

// personaActions: her panel's actions that are the switch's own.
var personaActions = map[string]bool{"persona": true, "persona_voice": true, "persona_attire": true}

// Action takes her panel's `persona NAME`, `persona_voice NAME VOICE` and `persona_attire NAME ATTIRE`, and where
// her moods run `persona_hold NAME MOOD`; any other action is not its own.
func (h *personaHost) Action(action, arg string) (bool, error) {
	if !personaActions[action] && !(action == "persona_hold" && h.moods != nil) {
		return false, nil
	}
	if who := h.asksAs(); who != core.Owner {
		return true, fmt.Errorf("who is here is the owner's choice (asked as %s)", who)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if action != "persona" {
		return true, h.choose(action, arg)
	}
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

// choose takes one choice for one of them (NAME and the value, "" its own), keeps it and tells her screens. A voice
// is given to her dialogue at once when that one is here: refused there, nothing is kept.
func (h *personaHost) choose(action, arg string) error {
	name, val, _ := strings.Cut(strings.TrimSpace(arg), " ")
	val = strings.TrimSpace(val)
	b, err := h.reg.Get(strings.ToLower(name))
	if err != nil {
		return err
	}
	was, wasNina := h.k.Choices[b.Name], h.k.NinaVoice
	c := was
	switch action {
	case "persona_voice":
		if val != "" && !oneOf(dialogue.LiveVoices, val) {
			return fmt.Errorf("persona_voice: %q is not one of her voice model's voices", val)
		}
		if c.Voice = val; !b.StandsIn {
			c.Voice, h.k.NinaVoice = "", val
		}
	case "persona_attire":
		if val = strings.ToLower(val); val != "" && !oneOf(b.AttireNames(), val) {
			return fmt.Errorf("persona_attire: %q is not one of %s's attires", val, b.Said)
		}
		c.Attire = val
	case "persona_hold":
		if val != "" && !oneOf(h.moodsOf(b), val) {
			return fmt.Errorf("persona_hold: %q is not one of %s's moods", val, b.Said)
		}
		if !b.StandsIn { // Nina's hold is her look: her core's own setting, hers whoever is here, and kept there
			if err := h.moods.HoldMood("", val); err != nil {
				return err
			}
			h.publish()
			return nil
		}
		if h.here(b) { // at once; one who is not here: when it comes (temper)
			if err := h.moods.HoldMood(b.Name, val); err != nil {
				return err
			}
		}
		c.Hold = val
	}
	h.keep(b.Name, c)
	if action == "persona_voice" && h.here(b) {
		if err := h.d.SetVoiceName(h.voiceOf(b)); err != nil {
			h.keep(b.Name, was)
			h.k.NinaVoice = wasNina
			return err
		}
	}
	if err := h.save(); err != nil {
		h.d.Log("persona_error", map[string]any{"name": b.Name, "err": "not kept: " + err.Error()})
	}
	h.publish()
	return nil
}

// keep: one stand-in's choices (none left: no entry).
func (h *personaHost) keep(name string, c choice) {
	if c == (choice{}) {
		delete(h.k.Choices, name)
		return
	}
	if h.k.Choices == nil {
		h.k.Choices = map[string]choice{}
	}
	h.k.Choices[name] = c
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

// publish: who can be here and who is (her log's sticky kind personas): for each, its names, its own voice (and its
// package's other one), the voice chosen for it, the folder of its face's frames as it wears it in the car ("" Nina:
// her view's own faces), and its attires with the one it wears where it has any. With them her voice model's voices,
// to choose among.
func (h *personaHost) publish() {
	var list []map[string]any
	for _, b := range h.reg.List() {
		e := map[string]any{"name": b.Name, "said": b.Said, "stands_in": b.StandsIn, "here": h.here(b)}
		if b.StandsIn {
			e["voice"], e["credit"] = b.Voice.Default, b.Credit
			e["face"] = b.FaceOf(h.attireOf(b))
			if b.Voice.Alternative != "" {
				e["alternative"] = b.Voice.Alternative
			}
			if as := b.AttireNames(); len(as) > 0 {
				e["attires"], e["attire"] = as, h.attireOf(b)
			}
		}
		if v := h.voiceOf(b); v != "" && (!b.StandsIn || v != b.Voice.Default) {
			e["chosen_voice"] = v
		}
		if ms := h.moodsOf(b); h.moods != nil && len(ms) > 0 { // where her moods run: its moods, and the one held
			e["moods"] = ms
			hold := h.k.Choices[b.Name].Hold
			if !b.StandsIn {
				hold = h.moods.HeldMood("")
			}
			if hold != "" {
				e["hold"] = hold
			}
		}
		list = append(list, e)
	}
	voices := append([]string(nil), dialogue.LiveVoices...)
	sort.Strings(voices)
	h.d.Log("personas", map[string]any{"personas": list, "voices": voices})
}
