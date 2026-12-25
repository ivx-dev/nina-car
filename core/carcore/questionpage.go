package carcore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	theia "github.com/perotheia/theia/go"

	"github.com/nina-ai-dev/nina-core/core"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// Her questions on a page of the car's shell (EXP-T15's (B); ivx-controller, 25 December 2026, s-fd30baf8). Today a
// question of hers is a card in her own window only: with her window small nobody sees it, and no dial answers it.
// This node gives the open cards to a page of IVI Core's, which draws them with Nina Live's own card
// (nina-kiosk nina-choice.js) and carries a press back. Nothing is decided here or there: her core alone answers a
// question (the rule after EXP-T15), a press goes to her panel's own handler as one in her window does, and the page
// shows as open only what her core says is open. No word of a card is read or changed on the way.
//
// The model is the pages' (system.nina_page), as her settings page has it:
//
//	/api/cards        read:   {"cards": [core.CardView, …]}  the cards open now, each as her panel's event "card" has it
//	/api/do           change: {"action": "choice_answer", "arg": "{card, generation, option}"}  and no other action
//	event "state"     the same JSON as /api/cards, whole, at each change, numbered
//
// The state is told whole and never as a change to it, so one event brings a page up to date whatever it missed; a
// page that sees a gap in the numbers, or another start, reads. In a car the page's first state is its own read (the
// model's PageNow answer carries a stamp and no body); at her pages' own door (a desktop) it is told when the stream
// begins. A card that is withdrawn on the road, answered, lapsed or replaced is not in the state: gone from the page.
//
// NOT HERE: a card of several (ticked and unticked by choice_tick before its Done): no screen of a car ticks today,
// her own window neither, so the page is not given a card it could not answer.
//
// Behind -question-page, off: without it the node is not there.
const (
	// The ledger's id of the page and its name as IVI Core has it (ivx manifests/addresses.yaml, the row ivx-plugin
	// gave and ivx-controller agreed to on s-fd30baf8, 25 December 2026: {id: 26, name: nina-question, prefix:
	// question, package: system.nina_question}; the package is the row's label, as her settings page's is: the model
	// served is the pages', system.nina_page).
	questionPageID      = 26
	questionPageName    = "nina-question"
	questionPageVersion = "0.1.0"
	questionCards       = "/api/cards"
)

type questionPage struct {
	start string
	// open: her core's cards open now (core.OpenCards)
	open func() []core.CardView
	// call: her panel inside this process (dialogue.PanelCall): where a press in her own window goes
	call func(ctx context.Context, method, path string, body []byte) (int, []byte, error)
	log  func(kind string, data map[string]any)
	mu   sync.Mutex
	n    uint64
	told []byte // the state told last; nil: none yet
}

// cards: the state: the cards open now that a press can answer.
func (p *questionPage) cards() []byte {
	open := []core.CardView{}
	for _, v := range p.open() {
		if v.Multiple {
			continue
		}
		open = append(open, v)
	}
	b, err := json.Marshal(map[string]any{"cards": open})
	if err != nil { // a view is plain data: it does not happen
		return []byte(`{"cards":[]}`)
	}
	return b
}

// answer: what the page asked: the cards open now, or a press given to her panel. Every other path, and every other
// action, is 404 in her panel's form, and her panel is not asked.
func (p *questionPage) answer(ctx context.Context, path string, body []byte) (uint32, []byte) {
	route, _, _ := strings.Cut(path, "?")
	switch {
	case route == questionCards && len(body) == 0:
		b := p.cards()
		if len(b) > pageBodyMost {
			p.log("page_refused", map[string]any{"plugin": questionPageName, "path": route, "bytes": len(b)})
			return refusal(413, "too long for the car")
		}
		return 200, b
	case route == "/api/do" && len(body) > 0:
		var a struct{ Action string }
		if json.Unmarshal(body, &a) != nil || a.Action != pressAction {
			p.log("page_refused", map[string]any{"plugin": questionPageName, "path": route, "action": a.Action})
			return refusal(404, fmt.Sprintf("not in the car yet (%s)", a.Action))
		}
		status, out, err := p.call(ctx, "POST", "/api/do", body)
		if err != nil { // her panel has not started: the page asks again when she is there
			return refusal(503, err.Error())
		}
		if len(out) > pageBodyMost {
			return refusal(413, "too long for the car")
		}
		return uint32(status), out
	}
	p.log("page_refused", map[string]any{"plugin": questionPageName, "path": route})
	return refusal(404, "not in the car")
}

// news: the state as an event, numbered, when it is another than the one told last; nil when it is the same. One too
// long for the model's bound takes its number and is not sent: the page sees the gap and reads.
func (p *questionPage) news() *np.PageEvent {
	b := p.cards()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.told != nil && bytes.Equal(b, p.told) {
		return nil
	}
	p.told = b
	p.n++
	if len(b) > pageBodyMost {
		p.log("page_refused", map[string]any{"plugin": questionPageName, "event": stateWord, "bytes": len(b)})
		return nil
	}
	return &np.PageEvent{Plugin: questionPageID, Start: p.start, Number: p.n, Name: stateWord, Body: b}
}

// serveQuestions adds the page's node to her process: it answers Now and Call, and tells the open cards at each
// change of one (her panel's event "card": her core has changed by then). Before the agent runs. With door (a
// desktop's Nina Qt, no IVI Core: a is nil) the same page is answered and told at her pages' own door; with both, both.
func serveQuestions(ctx context.Context, a *port.Agent, door *pageDoor, open func() []core.CardView,
	call func(ctx context.Context, method, path string, body []byte) (int, []byte, error),
	events func() (<-chan map[string]any, func()), log func(kind string, data map[string]any)) {
	p := &questionPage{start: doorStart(), open: open, call: call, log: log}
	var node *theia.Node
	if a != nil {
		n := a.Serve(port.Served{ID: questionPageID, Name: questionPageName, Version: questionPageVersion,
			Model: servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, np.File_system_nina_page_nina_page_proto)})
		p.start = a.Start(questionPageID)
		theia.OnCall(n, func(*np.PageNow) (*np.PageState, error) {
			return &np.PageState{Stamp: &ivx.PluginStamp{Start: p.start, Revision: 1}, Plugin: questionPageID}, nil
		})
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
		at = door.addState(questionPageID, p.answer, p.cards)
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
				if e["ev"] != cardKind {
					continue
				}
				m := p.news()
				if m == nil {
					continue
				}
				at.tell(m)
				if node == nil {
					continue
				}
				if err := node.Broadcast(m); err != nil { // nobody was told: the page has it by its next read
					log("page_refused", map[string]any{"plugin": questionPageName, "event": stateWord, "error": err.Error()})
				}
			}
		}
	}
	if a != nil {
		a.Go(questionPageName+"_events", loop)
		return
	}
	go loop(ctx)
}
