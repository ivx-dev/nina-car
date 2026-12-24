package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	theia "github.com/perotheia/theia/go"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// keyboardnode.go: the voice key of the car's keyboard (ivx steps/keyboard-cases.md; the owner, 24 December 2026:
// "OpenVirtualKeyboard - clone it. check if we can add voice input"). The keyboard is the System UI's, a process of
// its own; the hearing is hers (fsttm-live's dictation: while it is on, what is heard is text for the focused field
// and no word to her). This node is the road between them, over Theia, with the messages her pages have already
// (system.nina_page), and no model of its own:
//
//	PageCall /api/do {"action":"dictate","arg":"on"|"off"|"none"}   answered by her panel inside this process
//	PageEvent "ev" {"ev":"dictated","seq":n,"text":"...","final":b}  the words for the field, numbered
//	PageEvent "ev" {"ev":"dictation","on":b,"to":"field|nobody|her","why":"asked|silence|gone|mic|aside"}
//
// NOTHING ELSE IS LET THROUGH: no other action, no other path, no read of her state. It is no plugin and has no card
// (ivx-controller): no plugin.yaml, not on the Plugins list; it says no Attach; served whenever her port runs. It is
// not her settings page's node: a web page must never be able to turn the hearing on.
//
// Whose rules: the caller sends K7 and K9 (parked only; a secret field, or one that does not tell what it is:
// "none"). Hers already: K5 (a field's hearing goes off by itself after the silence) and K15 (nothing begun for the
// field becomes a word to her). And here: when IVI Core's address goes (the System UI ended or fell), whoever asked is
// no longer there: the hearing is hers again at once.

const (
	keyboardName = "keyboard"
	// The ledger's type of this node (ivx manifests/addresses.yaml at 2e46d45, role nina-keyboard, package
	// system.nina_page): her process's instance. Its events say plugin 0: the ledger never gives 0 to a plugin, so
	// every page that hears one drops it, and the keyboard's panel takes only 0 (ivx).
	keyboardType = 0xd0495309
)

// keyboardNode: her panel asked for the keyboard, and what is told of it numbered.
type keyboardNode struct {
	start string
	// call: her panel inside this process (dialogue.PanelCall)
	call func(ctx context.Context, method, path string, body []byte) (int, []byte, error)
	log  func(kind string, data map[string]any)
	mu   sync.Mutex
	n    uint64 // the number of the last event
	held bool   // the keyboard asked for a hearing that is not hers (on, none) and has not given it back
}

// answer: what the keyboard asked. One thing alone is the keyboard's: whose the hearing is.
func (k *keyboardNode) answer(ctx context.Context, path string, body []byte) (uint32, []byte) {
	route, _, _ := strings.Cut(path, "?")
	var a struct{ Action, Arg string }
	if route != "/api/do" || len(body) == 0 || json.Unmarshal(body, &a) != nil || a.Action != "dictate" {
		k.log("keyboard_refused", map[string]any{"path": route, "action": a.Action})
		return refusal(404, fmt.Sprintf("not the keyboard's (%s %s)", route, a.Action))
	}
	sent, _ := json.Marshal(map[string]string{"action": "dictate", "arg": a.Arg}) // these two and nothing beside them
	status, out, err := k.call(ctx, "POST", "/api/do", sent)
	if err != nil { // her panel has not started: the keyboard's key stays off
		return refusal(503, err.Error())
	}
	if status == 200 {
		k.mu.Lock()
		k.held = a.Arg != "off"
		k.mu.Unlock()
	}
	return uint32(status), out
}

// event: one event of her panel's stream as the keyboard is told it, numbered; nil when it is not the keyboard's.
func (k *keyboardNode) event(e map[string]any) *np.PageEvent {
	kind, _ := e["ev"].(string)
	if kind != "dictated" && kind != "dictation" {
		return nil
	}
	if on, _ := e["on"].(bool); kind == "dictation" && !on && e["to"] == "her" { // hers again, by whoever: nothing is held
		k.mu.Lock()
		k.held = false
		k.mu.Unlock()
	}
	b, err := json.Marshal(e)
	k.mu.Lock()
	k.n++
	n := k.n
	k.mu.Unlock()
	if err != nil || len(b) > pageBodyMost { // it takes its number and is not sent: the keyboard sees the gap
		k.log("keyboard_refused", map[string]any{"event": kind, "bytes": len(b)})
		return nil
	}
	return &np.PageEvent{Start: k.start, Number: n, Name: "ev", Body: b}
}

// core: IVI Core's address came or went. Gone, whoever asked for the hearing is not there to give it back: it is hers
// again at once, and not only when the silence ends it (a person who goes on speaking would be heard by nobody).
func (k *keyboardNode) core(up bool) {
	k.mu.Lock()
	held := k.held
	if !up {
		k.held = false
	}
	k.mu.Unlock()
	if up || !held {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), pageCallWait)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"action": "dictate", "arg": "off"})
	status, _, err := k.call(ctx, "POST", "/api/do", body)
	d := map[string]any{"status": status}
	if err != nil {
		d["error"] = err.Error()
	}
	k.log("keyboard_gone", d)
}

// serveKeyboard adds the keyboard's node to her process: it answers Call, and tells her panel's events of a field's
// hearing. Before the agent runs. call: her panel inside this process; events: her panel's stream.
func serveKeyboard(a *port.Agent, call func(ctx context.Context, method, path string, body []byte) (int, []byte, error),
	events func() (<-chan map[string]any, func()), log func(kind string, data map[string]any)) {
	k := &keyboardNode{start: doorStart(), call: call, log: log}
	n := a.Own(keyboardName, keyboardType, func(up bool) { go k.core(up) }) // her panel's call must not hold Theia's own turn
	theia.OnCall(n, func(r *np.PageCall) (*np.PageAnswer, error) {
		ctx, cancel := context.WithTimeout(context.Background(), pageCallWait)
		defer cancel()
		status, body := k.answer(ctx, r.Path, r.Body)
		return &np.PageAnswer{Status: status, Body: body}, nil
	})
	port.Tells[*np.PageEvent](a, n)
	a.Go(keyboardName+"_events", func(ctx context.Context) error {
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
				if m := k.event(e); m != nil {
					if err := n.Broadcast(m); err != nil { // nobody was told: the keyboard sees the gap at the next one
						log("keyboard_refused", map[string]any{"event": e["ev"], "error": err.Error()})
					}
				}
			}
		}
	})
}
