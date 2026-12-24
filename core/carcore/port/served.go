package port

import (
	"context"
	"strconv"
	"time"

	theia "github.com/perotheia/theia/go"
	"google.golang.org/protobuf/proto"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
)

// The ledger's address of IVI Core (ivx manifests/addresses.yaml, ivi-core).
const coreType = 0xd0495302

// How long she waits for IVI Core's answer to Attach, and until she says it again: without an answer, and after a no
// (ivx-hmi plugins/common/Attach.cc, the same numbers a plugin's own process has).
const (
	attachWait    = 500 * time.Millisecond
	attachAgain   = time.Second
	attachRefused = 5 * time.Second
)

// How long she waits for the supervisor's answer about a group, and until she asks again (a test has them shorter).
var tellsWait, tellsAgain = 2 * time.Second, 5 * time.Second

// Served is one of her own cards as the car has it: a plugin to IVI Core as any other, whose node is in her process
// (the owner, 24 December 2026: "Nina owns presenter, but IVI Core gets the views. Basically same mechanism as in
// plugins"). It has no process, and nothing for her port: she does not attach to herself.
type Served struct {
	ID            uint32 // the ledger's: the node's instance
	Name, Version string
	Model         string // what Attach says of its messages
}

type served struct {
	Served
	node  *theia.Node
	start string
	core  chan bool // IVI Core's address came or went
}

// Serve adds the node of one of her own cards, at the plugins' address. Before Run; what it answers is set on the node
// that is returned (theia.OnCall), and what it tells with Told. It says Attach to IVI Core each time IVI Core's address
// appears, until it is answered.
func (a *Agent) Serve(s Served) *theia.Node {
	at := a.node.Addr().Instance // every instance of a second stack on one host is moved by the same number
	v := &served{Served: s, start: newStart(time.Now()), core: make(chan bool, 8)}
	v.node = a.proc.Node(s.Name, theia.Addr{Type: pluginType, Instance: at + s.ID})
	a.mu.Lock()
	a.served[s.ID] = v
	a.mu.Unlock()
	v.node.OnInit(func() error {
		return v.node.WatchAddrs(coreType, at, at, func(_ theia.Addr, up bool) {
			select {
			case v.core <- up:
			default: // it is told as often as that; the last one is what counts, and a full queue has a newer one
			}
		})
	})
	a.proc.Go(s.Name, func(ctx context.Context) error {
		v.attach(ctx, a, theia.Addr{Type: coreType, Instance: at})
		return nil
	})
	return v.node
}

// Tells lets a served card's node tell T to whoever listens, which is its view: a broadcast to T's group
// (theia.Node.Broadcast). Before Run. Theia's supervisor keeps the groups: until it has answered she knows no member,
// what is told goes to nobody, and a view has the state by its read when it reaches the node. Said once in her log
// when it does not answer.
func Tells[T proto.Message](a *Agent, n *theia.Node) {
	a.proc.Go(n.Name()+"_tells", func(ctx context.Context) error {
		for said := false; ; {
			c, cancel := context.WithTimeout(ctx, tellsWait)
			err := theia.Watch[T](c, n)
			cancel()
			if err == nil {
				a.log("served_tells", map[string]any{"plugin": n.Name(), "tells": true})
				return nil
			}
			if !said {
				said = true
				a.log("served_tells", map[string]any{"plugin": n.Name(), "tells": false, "why": err.Error()})
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(tellsAgain):
			}
		}
	})
}

// Go runs fn beside her nodes: it ends when her process does (the context). Before Run.
func (a *Agent) Go(name string, fn func(context.Context) error) { a.proc.Go(name, fn) }

// Start names this start of her process to a served card's view: the first field of its stamps.
func (a *Agent) Start(id uint32) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v := a.served[id]; v != nil {
		return v.start
	}
	return ""
}

// attach says to IVI Core that the card is there, each time its address appears, until it is answered.
func (v *served) attach(ctx context.Context, a *Agent, at theia.Addr) {
	ask := func() (ivx.PluginReason, error) {
		ref := theia.NewRef("core_port", at)
		defer ref.Close()
		c, cancel := context.WithTimeout(ctx, attachWait)
		defer cancel()
		rep, err := theia.Call[*ivx.PluginAttached](c, ref, &ivx.PluginAttach{Plugin: v.ID, Name: v.Name, Start: v.start,
			Version: v.Version, Model: v.Model})
		if err != nil {
			return 0, err
		}
		return rep.Reason, nil
	}
	present, due, said := false, false, ""
	for {
		var again <-chan time.Time
		if present && due {
			reason, err := ask()
			wait, now := attachAgain, "no answer"
			switch {
			case err == nil && reason == ivx.PluginReason_PluginReason_PLUGIN_OK:
				due, now = false, "ok"
			case err == nil:
				wait, now = attachRefused, reason.String()
			}
			if now != said { // once for each turn of it, not at every try
				said = now
				a.log("served", map[string]any{"plugin": v.Name, "id": v.ID, "start": v.start, "core": now})
			}
			if due {
				again = time.After(wait)
			}
		}
		select {
		case <-ctx.Done():
			return
		case up := <-v.core:
			present, due, said = up, up, "" // each time it appears is said anew
		case <-again:
		}
	}
}

// newStart: the name of this start, as a plugin's process makes its own (base 36 of the time in ms).
func newStart(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 36) }

// Own adds a node of hers that is no plugin and has no card: at a type of its own in the ledger, her process's
// instance. It says no Attach to anybody. core is told each time IVI Core's address comes or goes (nil: not asked):
// whoever calls such a node lives in IVI Core's process. Before Run; what it answers is set on the node that is
// returned (theia.OnCall), and what it tells with Tells.
func (a *Agent) Own(name string, typ uint32, core func(up bool)) *theia.Node {
	at := a.node.Addr().Instance // every instance of a second stack on one host is moved by the same number
	n := a.proc.Node(name, theia.Addr{Type: typ, Instance: at})
	if core != nil {
		n.OnInit(func() error {
			return n.WatchAddrs(coreType, at, at, func(_ theia.Addr, up bool) { core(up) })
		})
	}
	return n
}
