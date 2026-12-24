package carcore

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"

	"github.com/nina-ai-dev/nina-core/core"
)

// Her cards that ask, on her screens in the car (s-6cc9d47a steps/question-card.md): what Nina Live does, and nothing
// of the car's own. Her core projects every open card into one view (core.CardView) and tells it at each change; it
// goes to her panel as the event "card", which her panel keeps with her conversation, so a view that opens later has
// it. A press comes back as the action "choice_answer" with the card, its generation and the option.
//
// A question before a deed is such a card while the car stands: on the road, and where the car's state is not known,
// her core withdraws it (the question stays open, in words) and opens it again when the car stands.
//
// A press is the same yes a voice gives, and carries the role of whoever is at that screen as her core has it: in
// the car every screen is the owner's today, since no seat gives a role yet (the owner's open question on a touch's
// role).

// cardKind is her panel's event of a card, and pressAction her panel's action of a press, as Nina Live's are.
const (
	cardKind    = "card"
	pressAction = "choice_answer"
)

// askedCards declares the event's kind to her panel (before her plugins start) and gives what tells a card's view
// and what takes a press.
func askedCards(d *dialogue.Dialogue, k *core.Core) (tell func(core.CardView), press func(action, arg string) (bool, error)) {
	d.DeclareKinds(map[string]dialogue.Kind{cardKind: {Shown: true, Convo: true}})
	tell = func(v core.CardView) { d.Log(cardKind, map[string]any{"card": v}) }
	press = func(action, arg string) (bool, error) {
		if action != pressAction {
			return false, nil
		}
		var t struct{ Card, Generation, Option string }
		if err := json.Unmarshal([]byte(arg), &t); err != nil || t.Card == "" || t.Option == "" {
			return true, fmt.Errorf("%s: {card, generation, option}: %v", pressAction, err)
		}
		said, err := k.CardAnswer(t.Card, t.Generation, t.Option)
		if err == nil && strings.TrimSpace(said) != "" { // what came of it, for her to say (a way's steps; a question's yes says nothing here)
			err = d.NoteKey(cardKind+" "+t.Card, "important", said)
		}
		return true, err
	}
	return tell, press
}
