package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/status"

	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// Day and night (ivx-docs IVX-HMI-DAY v0.1 §2 and §4): the person's setting, Auto, Light or Dark, drawn by the car's own
// card on her settings page (ivx-hmi plugins/settings/web/car.js, ivx-appearance-card) and kept by her, the presenter,
// in the car's one profile (the owner's: her home). Asked of her at `/api/appearance`, as the software is:
//
//	{do: "state"}                              -> {choice, daynight}
//	{do: "set", choice: "auto"|"light"|"dark"} -> {done: true, choice} | {done: false, reason} | {error}
//
// With it she tells what the car senses, DayNightMode (VSS Vehicle.Cabin.Infotainment.HMI.DayNightMode, DAY or NIGHT,
// from its provider, cmd/nina-car-daynight), as she hears it on the Databroker. Both go out in her stream as one event,
// `appearance` {choice, daynight}, at her start, at a choice kept, and at each change of day and night; daynight is
// "day" or "night", or "" while she has heard none. Who shows it is the System UI (system-ui/Appearance.h): her persona
// line tells it (contract 4, `look` and `daynight`). The event is not kept for a stream that begins later, so the state
// carries daynight too: one who listens asks it after its stream begins (Nina Qt at each connection), and misses no
// change. Nothing here decides what the screen shows.

// AppearancePath: where the choice is kept, under her home.
func AppearancePath(home string) string {
	return filepath.Join(home, ".local", "share", "nina-car", "appearance.json")
}

// appearanceChoices: the setting's three words; auto is the default (IVX-HMI-DAY §2).
var appearanceChoices = map[string]bool{"auto": true, "light": true, "dark": true}

type appearance struct {
	path string
	tell func(kind string, data map[string]any) // her stream (her dialogue's Log)

	mu       sync.Mutex
	choice   string
	daynight string // "day", "night", "" none heard
}

// openAppearance: the choice kept at path, auto when there is none or it is not one of the three.
func openAppearance(path string, tell func(kind string, data map[string]any)) *appearance {
	a := &appearance{path: path, tell: tell, choice: "auto"}
	if b, err := os.ReadFile(path); err == nil {
		var kept struct{ Choice string }
		if json.Unmarshal(b, &kept) == nil && appearanceChoices[kept.Choice] {
			a.choice = kept.Choice
		}
	}
	return a
}

// told: the event as it stands (at her start).
func (a *appearance) told() {
	a.mu.Lock()
	e := map[string]any{"choice": a.choice, "daynight": a.daynight}
	a.mu.Unlock()
	a.tell("appearance", e)
}

// sense: DayNightMode as heard (VSS's DAY or NIGHT; another word is none and changes nothing). Told when it changes.
func (a *appearance) sense(mode string) {
	word := map[string]string{"DAY": "day", "NIGHT": "night"}[mode]
	if word == "" {
		return
	}
	a.mu.Lock()
	if word == a.daynight {
		a.mu.Unlock()
		return
	}
	a.daynight = word
	a.mu.Unlock()
	a.told()
}

// answer: the card's call.
func (a *appearance) answer(body []byte) (uint32, []byte) {
	var asked struct {
		Do     string `json:"do"`
		Choice string `json:"choice"`
	}
	if err := json.Unmarshal(body, &asked); err != nil {
		return refusal(400, "the question is no JSON")
	}
	switch asked.Do {
	case "state":
		a.mu.Lock()
		defer a.mu.Unlock()
		return pageJSON(map[string]any{"choice": a.choice, "daynight": a.daynight})
	case "set":
		if !appearanceChoices[asked.Choice] {
			return pageJSON(map[string]any{"done": false, "reason": "the choices are Auto, Light and Dark"})
		}
		a.mu.Lock()
		if err := keep(a.path, asked.Choice); err != nil {
			a.mu.Unlock()
			return pageJSON(map[string]any{"done": false, "reason": "it could not be kept: " + err.Error()})
		}
		was := a.choice
		a.choice = asked.Choice
		a.mu.Unlock()
		if was != asked.Choice {
			a.told()
		}
		return pageJSON(map[string]any{"done": true, "choice": asked.Choice})
	}
	return refusal(400, "the question is state or set")
}

// keep writes the choice whole or not at all (a file beside it, then renamed over it).
func keep(path, choice string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return errors.New("her home cannot be written")
	}
	b, _ := json.Marshal(map[string]string{"choice": choice})
	tmp := path + ".new"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return errors.New("her home cannot be written")
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return errors.New("her home cannot be written")
	}
	return nil
}

func pageJSON(v any) (uint32, []byte) {
	b, err := json.Marshal(v)
	if err != nil {
		return refusal(500, strings.TrimSpace(err.Error()))
	}
	return 200, b
}

// pathDayNight: the VSS path she listens to.
const pathDayNight = "Vehicle.Cabin.Infotainment.HMI.DayNightMode"

// hearDayNight listens to DayNightMode until ctx ends, again after each break (the Databroker coming and going). Her
// log has whether she hears it, never more: the value goes to her stream.
func hearDayNight(ctx context.Context, to vss.To, look *appearance, log func(kind string, data map[string]any)) {
	link, err := vss.Dial(to)
	if err != nil {
		log("daynight_link", map[string]any{"hears": false, "why": err.Error()})
		return
	}
	defer link.Close()
	hears := false
	for ctx.Err() == nil {
		err := link.Listen(ctx, []string{pathDayNight}, func(_ string, v *kuksa.Value) {
			if !hears {
				hears = true
				log("daynight_link", map[string]any{"hears": true})
			}
			look.sense(v.GetString_())
		})
		if hears && ctx.Err() == nil {
			hears = false
			log("daynight_link", map[string]any{"hears": false, "why": status.Code(err).String()})
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}
