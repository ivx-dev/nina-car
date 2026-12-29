package carcore

import (
	"context"
	"time"

	theia "github.com/perotheia/theia/go"

	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/narration"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_narration"
)

// "What I am doing and why" as a card of the car: the node of package narration's card, in her process, as her Timers
// card's is (timerscard.go). The model is system.nina_narration.

// The ledger's id of the card (ivx manifests/addresses.yaml, narration), its name and version as IVI Core has them
// installed.
const (
	narrationCardID      = 15
	narrationCardName    = "narration"
	narrationCardVersion = "0.1.1"
)

// narrationSettle: how long after a row of her trace she waits before telling: a call is several rows within
// milliseconds, and a view is told the step once (a test has it shorter).
var narrationSettle = 80 * time.Millisecond

// serveNarration adds the card's node to her process: it answers Now and Earlier, and tells the newest steps after
// her trace got a step. Before the agent runs. Her log's events are the sign that there is something to read, and have
// what a call was about (Card.Told): the rows are read from her log itself, so one that a full queue dropped is not
// lost, but on the disk a plugin's values are held (discreet), as they are in every row from before her restart.
func serveNarration(a *port.Agent, L *nlog.Log, log func(kind string, data map[string]any)) {
	node := a.Serve(port.Served{ID: narrationCardID, Name: narrationCardName, Version: narrationCardVersion,
		Model: servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, nr.File_system_nina_narration_nina_narration_proto)})
	c := &narration.Card{Start: a.Start(narrationCardID), Title: a.Title}
	events := L.Subscribe(64)
	if _, err := c.Read(context.Background(), L); err != nil {
		log("plugin_served_told", map[string]any{"plugin": narrationCardName, "error": "her log could not be read: " + err.Error()})
	}
	theia.OnCall(node, func(*nr.NarrationNow) (*nr.NarrationState, error) { return c.State(), nil })
	theia.OnCall(node, func(r *nr.NarrationBefore) (*nr.NarrationState, error) { return c.Earlier(r.Number), nil })
	port.Tells[*nr.NarrationState](a, node)
	a.Go(narrationCardName+"_changes", func(ctx context.Context) error {
		followNarration(ctx, events, c.Told, func() bool { ch, _ := c.Read(ctx, L); return ch }, c.News,
			func(st *nr.NarrationState) error { return node.Broadcast(st) }, log)
		return nil
	})
}

// followNarration tells the newest steps after her trace got one, once for the rows of one moment, until ctx ends.
// heard: every row as it is told; read: her log's new rows into the card, and whether a step was added; news: the state to tell, nil none.
func followNarration(ctx context.Context, events <-chan nlog.Event, heard func(nlog.Event), read func() bool, news func() *nr.NarrationState,
	tell func(*nr.NarrationState) error, log func(kind string, data map[string]any)) {
	var settle <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-events:
			heard(e)
			if e.Stream == "ontology" && settle == nil {
				settle = time.After(narrationSettle)
			}
		case <-settle:
			settle = nil
			for more := true; more; { // what was told by now, before it is read
				select {
				case e, open := <-events:
					if more = open; open {
						heard(e)
					}
				default:
					more = false
				}
			}
			if !read() {
				continue
			}
			st := news()
			if st == nil {
				continue
			}
			err := tell(st)
			d := map[string]any{"plugin": narrationCardName, "revision": st.Stamp.Revision, "steps": len(st.Steps)}
			if err != nil { // nobody was told: a view has it by its next read
				d["error"] = err.Error()
			}
			log("plugin_served_told", d)
		}
	}
}
