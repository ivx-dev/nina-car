package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	theia "github.com/perotheia/theia/go"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// Her settings in the car as Nina Live's own page (the owner, 24 December 2026: "Settings is quite complicated design,
// and it's owned by Nina as presenter. So the easy way is to borrow everything from Nina live panel. The endpoint
// conversion should be straightforward."): a plugin to IVI Core whose node is in her process, as her Timers card is.
// The model is system.nina_page (ivx manifests/nina_page.art, its one source): what the page asks its panel comes here
// as it is, its path and its JSON, and is answered by her panel's own handler inside this process
// (dialogue.PanelCall: the routes and the JSON a browser gets from Nina Live, written once); what her panel tells its
// pages goes out as it is. Nothing here reads what a setting means.
//
// Two paths are the car's own and not her panel's: `/api/software`, the car's software at Theia's UCM (software.go), and
// `/api/appearance`, day and night as the person chose it (appearance.go), whose event `appearance` the page is told too.
//
// What is the car's own is three lists, and they are all of the car's policy for the page: the paths a page may ask,
// the actions and preferences a car takes, and the parts of her state a car sends. What is on none of them is
// answered 404 with the reason in her panel's own form, {"error": …}, which the card shows on its line.

// The ledger's id of the page (ivx manifests/addresses.yaml, settings), its name and version as IVI Core has it
// installed, and the model's bound of an answer and of an event (package.art: max_size).
const (
	settingsPageID      = 16
	settingsPageName    = "settings"
	settingsPageVersion = "0.1.0"
	pageBodyMost        = 40000
	// pageCallWait: how long her panel may take over one call of the page (a setting kept, a persona changed)
	pageCallWait = 3 * time.Second
)

// settingsActions: her panel's actions a car takes from the page: do not disturb and its times of day (nina-core
// core/settings.go, core/dnd.go), and who is here (personas.go: the owner's choice among her and those installed
// who stand in for her). Her look, her temperament and her greeting's switch only where her moods run (moods.go:
// moodActions), and each one's own voice and attire (personas.go; its held mood where her moods run: moodActions).
// Not here: the task runner's models (a car has none); plugins, setup and backups, which are another machine's.
//
// The sound bubble's five (louder, quieter, sample, bubble_here, bubble_reset) are her dialogue's own; what they
// set is applied to her voice by the car (sound.Carries). The music does not follow it here: its level is the audio
// service's and the person's (the bar's volume).
var settingsActions = map[string]bool{"dnd": true, "dnd_spans": true, "persona": true, "persona_voice": true, "persona_attire": true,
	"louder": true, "quieter": true, "sample": true, "bubble_here": true, "bubble_reset": true}

// settingsPrefs: the preferences the page may change: the two rows her settings card shows where the machine has them,
// and how far her voice carries.
var settingsPrefs = map[string]bool{"noise_filter": true, "bubble": true}

// settingsFacts: the kinds of her state's facts the page's cards read (a card appears only when its part comes), and
// settingsParts: the parts of "settings" a car has ("market" is the car's own view of her packages: packagescard.go).
// A part of a home or of another machine (backups, the setup's steps, a messenger's groups, a screen that stays
// still, an account's line, a home's plugins) is not sent, whoever may one day fill it.
var (
	settingsFacts = map[string]bool{"settings": true, "personas": true, "appearance": true}
	settingsParts = map[string]bool{"ev": true, "name": true, "persona": true, "dnd": true, "greet": true,
		"personas": true, "weights": true, "min_stay": true, "advantage": true, "task_models": true, "market": true}
)

// does: the actions and the preferences she takes from the page in this car, by name: a part of her state of the car's
// own, by which the page shows of each card only the rows that work (ivx-hmi plugins/settings/web/page.js).
func does(moods bool) []string {
	var names []string
	for n := range settingsActions {
		names = append(names, n)
	}
	for n := range moodActions {
		if moods {
			names = append(names, n)
		}
	}
	for n := range settingsPrefs {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// personasAsLive: who can be here in the form Nina Live's card reads ({list: [{name, said, stands_in, voice,
// alternative, chosen_voice, attires, attire}], active, voices}), from the car's ({personas: [{name, said, stands_in,
// here, voice, face, …}], voices}: her view's typed form, which stays as it is, with the choices beside). The other
// parts of the event are kept. Nina's own voice, where none is chosen for her, is her voice model's own: the card's
// line for it reads "default". A persona's moods and the one held come only where her moods run.
func personasAsLive(car []byte) ([]byte, error) {
	var e map[string]json.RawMessage
	if err := json.Unmarshal(car, &e); err != nil {
		return nil, err
	}
	var who []struct {
		Name     string   `json:"name"`
		Said     string   `json:"said"`
		StandsIn bool     `json:"stands_in"`
		Here     bool     `json:"here,omitempty"`
		Voice    string   `json:"voice"`
		Other    string   `json:"alternative,omitempty"`
		Chosen   string   `json:"chosen_voice,omitempty"`
		Attires  []string `json:"attires,omitempty"`
		Attire   string   `json:"attire,omitempty"`
		Moods    []string `json:"moods,omitempty"`
		Hold     string   `json:"hold,omitempty"`
		Credit   string   `json:"credit,omitempty"`
		Face     string   `json:"face,omitempty"`    // the folder of its frames: not for the page, which has
		Picture  string   `json:"picture,omitempty"` // the address IVI Core serves the first of them at (ivx-hmi ivi-core/web/WebPages.cpp)
	}
	if len(e["personas"]) > 0 {
		if err := json.Unmarshal(e["personas"], &who); err != nil {
			return nil, err
		}
	}
	active := ""
	for i := range who {
		if who[i].Here {
			active = who[i].Name
		}
		who[i].Here = false
		if who[i].Face != "" {
			who[i].Picture = "/-/face/" + who[i].Name + "/" + filepath.Base(who[i].Face)
		}
		who[i].Face = ""
		if !who[i].StandsIn && who[i].Voice == "" {
			who[i].Voice = "default"
		}
	}
	delete(e, "personas")
	var err error
	if e["list"], err = json.Marshal(who); err != nil {
		return nil, err
	}
	if e["active"], err = json.Marshal(active); err != nil {
		return nil, err
	}
	return json.Marshal(e)
}

// settingsPage: her panel asked for the page, and the page's events numbered.
type settingsPage struct {
	start string
	// call: her panel inside this process (dialogue.PanelCall)
	call func(ctx context.Context, method, path string, body []byte) (int, []byte, error)
	log  func(kind string, data map[string]any)
	// moods: her moods run in this car (moods.go): her look and her temperament are taken from the page
	moods bool
	// ucm: who is asked of the car's software (software.go); parked: whether the car stands as her car watch says
	ucm    imageAsker
	parked func() (yes, known bool)
	// look: day and night as the person chose it (appearance.go); nil: the path is not the car's
	look *appearance
	mu   sync.Mutex
	n     uint64 // the number of the last event
}

// refusal: an answer that is none, in her panel's form.
func refusal(status uint32, why string) (uint32, []byte) {
	b, _ := json.Marshal(map[string]string{"error": why})
	return status, b
}

// answer: what the page asked, answered: by her panel where a car has it, else 404 and why. A body means a change
// (her panel's POST), none a read.
func (p *settingsPage) answer(ctx context.Context, path string, body []byte) (uint32, []byte) {
	route, _, _ := strings.Cut(path, "?")
	if route == "/api/software" && len(body) > 0 && p.ucm != nil {
		return software(ctx, p.ucm, body, p.parked)
	}
	if route == "/api/appearance" && len(body) > 0 && p.look != nil {
		return p.look.answer(body)
	}
	method := "GET"
	switch {
	case route == "/api/state" && len(body) == 0:
	case route == "/api/do" && len(body) > 0:
		var a struct{ Action string }
		if json.Unmarshal(body, &a) != nil || !(settingsActions[a.Action] || p.moods && moodActions[a.Action]) {
			p.log("page_refused", map[string]any{"plugin": settingsPageName, "path": route, "action": a.Action})
			return refusal(404, fmt.Sprintf("not in the car yet (%s)", a.Action))
		}
		method = "POST"
	case route == "/api/prefs" && len(body) > 0:
		var patch map[string]json.RawMessage
		if json.Unmarshal(body, &patch) != nil {
			return refusal(400, "the preferences are no JSON")
		}
		for k := range patch {
			if !settingsPrefs[k] {
				p.log("page_refused", map[string]any{"plugin": settingsPageName, "path": route, "pref": k})
				return refusal(404, fmt.Sprintf("not in the car yet (%s)", k))
			}
		}
		method = "POST"
	default:
		p.log("page_refused", map[string]any{"plugin": settingsPageName, "path": route})
		return refusal(404, "not in the car")
	}
	var sent []byte
	if method == "POST" {
		sent = body
	}
	status, out, err := p.call(ctx, method, path, sent)
	if err != nil { // her panel has not started: the page asks again when she is there
		return refusal(503, err.Error())
	}
	if route == "/api/state" && status == 200 {
		if out, err = stateOfACar(out, p.moods); err != nil {
			return refusal(500, "her state is no JSON: "+err.Error())
		}
	}
	if len(out) > pageBodyMost {
		p.log("page_refused", map[string]any{"plugin": settingsPageName, "path": route, "bytes": len(out)})
		return refusal(413, "too long for the car")
	}
	return uint32(status), out
}

// stateOfACar: her panel's state with the facts the page's cards read (of "settings" the parts a car has, who can be
// here in Live's form), and what she does from the page in this car ("does").
func stateOfACar(state []byte, moods bool) ([]byte, error) {
	var st map[string]json.RawMessage
	if err := json.Unmarshal(state, &st); err != nil {
		return nil, err
	}
	var facts map[string]json.RawMessage
	if len(st["facts"]) > 0 {
		if err := json.Unmarshal(st["facts"], &facts); err != nil {
			return nil, err
		}
	}
	kept := map[string]json.RawMessage{}
	for k, v := range facts {
		if !settingsFacts[k] {
			continue
		}
		var err error
		switch k {
		case "settings":
			v, err = partsOfACar(v)
		case "personas":
			v, err = personasAsLive(v)
		}
		if err != nil {
			return nil, err
		}
		kept[k] = v
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	st["facts"] = b
	if st["does"], err = json.Marshal(does(moods)); err != nil {
		return nil, err
	}
	return json.Marshal(st)
}

// partsOfACar: of her settings, the parts a car has (settingsParts).
func partsOfACar(settings []byte) ([]byte, error) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(settings, &all); err != nil {
		return nil, err
	}
	for k := range all {
		if !settingsParts[k] {
			delete(all, k)
		}
	}
	return json.Marshal(all)
}

// event: one event of her panel's stream as the page is told it, numbered; nil when it is not one the page's cards
// read. One too long for the model's bound takes its number and is not sent: the page sees the gap and reads her state.
func (p *settingsPage) event(e map[string]any) *np.PageEvent {
	kind, _ := e["ev"].(string)
	if !settingsFacts[kind] {
		return nil
	}
	b, err := json.Marshal(e)
	switch {
	case err != nil:
	case kind == "settings":
		b, err = partsOfACar(b)
	case kind == "personas":
		b, err = personasAsLive(b)
	}
	p.mu.Lock()
	p.n++
	n := p.n
	p.mu.Unlock()
	if err != nil || len(b) > pageBodyMost {
		p.log("page_refused", map[string]any{"plugin": settingsPageName, "event": kind, "bytes": len(b)})
		return nil
	}
	return &np.PageEvent{Plugin: settingsPageID, Start: p.start, Number: n, Name: "ev", Body: b}
}

// state: that she is there, for the frame (the page has no state of its own beside her panel's).
func (p *settingsPage) state() *np.PageState {
	return &np.PageState{Stamp: &ivx.PluginStamp{Start: p.start, Revision: 1}, Plugin: settingsPageID}
}

// serveSettings adds the page's node to her process: it answers Now and Call, and tells her panel's events that the
// page's cards read. Before the agent runs. call: her panel inside this process; events: her panel's stream.
//
// With door (a desktop's Nina Qt, no IVI Core: a is nil) the same page is answered and told at her pages' own door
// (pagedoor.go); with both, both.
func serveSettings(ctx context.Context, a *port.Agent, door *pageDoor,
	call func(ctx context.Context, method, path string, body []byte) (int, []byte, error),
	events func() (<-chan map[string]any, func()), log func(kind string, data map[string]any), moods bool,
	ucm imageAsker, parked func() (yes, known bool), look *appearance) {
	p := &settingsPage{start: doorStart(), call: call, log: log, moods: moods, ucm: ucm, parked: parked, look: look}
	var node *theia.Node
	if a != nil {
		n := a.Serve(port.Served{ID: settingsPageID, Name: settingsPageName, Version: settingsPageVersion,
			Model: servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, np.File_system_nina_page_nina_page_proto)})
		p.start = a.Start(settingsPageID)
		theia.OnCall(n, func(*np.PageNow) (*np.PageState, error) { return p.state(), nil })
		theia.OnCall(n, func(r *np.PageCall) (*np.PageAnswer, error) {
			ctx, cancel := context.WithTimeout(context.Background(), pageCallWait)
			defer cancel()
			status, body := p.answer(ctx, r.Path, r.Body)
			return &np.PageAnswer{Status: status, Body: body}, nil
		})
		port.Tells[*np.PageState](a, n)
		port.Tells[*np.PageEvent](a, n)
		node = n
	}
	var at *doorPage
	if door != nil {
		at = door.add(settingsPageID, p.answer)
	}
	loop := func(ctx context.Context) error {
		evs, done := events()
		defer done()
		for {
			select {
			case <-ctx.Done():
				return nil
			case e, ok := <-evs:
				if !ok {
					return nil
				}
				if m := p.event(e); m != nil {
					at.tell(m)
					if node == nil {
						continue
					}
					if err := node.Broadcast(m); err != nil { // nobody was told: the page has it by its next read
						log("page_refused", map[string]any{"plugin": settingsPageName, "event": e["ev"], "error": err.Error()})
					}
				}
			}
		}
	}
	if a != nil {
		a.Go(settingsPageName+"_events", loop)
		return
	}
	go loop(ctx)
}
