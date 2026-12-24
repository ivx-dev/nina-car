package carcore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"sync"
	"unicode/utf8"

	theia "github.com/perotheia/theia/go"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/timers"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	tm "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_timers"
)

// Her Timers card in the car (the owner, 24 December 2026: "Nina owns presenter, but IVI Core gets the views. Basically
// same mechanism as in plugins"): a plugin to IVI Core whose node is in her process. The model is system.nina_timers
// (port/model/system/nina_timers/package.art, its one source): one read, Now, and the whole state told at each change. No operation changes a
// timer: Nina Live's card has none (a timer is set and cancelled by voice).

// The ledger's id of the card (ivx manifests/addresses.yaml, timers), its name and version as IVI Core has them
// installed, and the model's bounds (package.art: max_count, max_size; the last byte is the C side's end).
const (
	timersCardID      = 12
	timersCardName    = "timers"
	timersCardVersion = "0.1.0"
	timersShown       = 12
	timerWhat         = 63
	timerComesBack    = 47
)

// timersCard: the state as it was last given, and its number. The number goes up when what a view would show changed,
// and only then: IVI Core puts states in order by it.
type timersCard struct {
	start string
	mu    sync.Mutex
	rev   uint64
	last  *tm.TimersState // without its stamp
	told  uint64          // the number of the last state that was told
}

// state: her timers now, as the card's state, with its stamp.
func (c *timersCard) state(items []timers.Item) *tm.TimersState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked(items)
}

func (c *timersCard) stateLocked(items []timers.Item) *tm.TimersState {
	now := timersOf(items)
	if c.last == nil || !proto.Equal(c.last, now) {
		c.rev++
		c.last = now
	}
	out := proto.Clone(c.last).(*tm.TimersState)
	out.Stamp = &ivx.PluginStamp{Start: c.start, Revision: c.rev}
	return out
}

// news: the state to tell, or nil when the last one told is still what there is.
func (c *timersCard) news(items []timers.Item) *tm.TimersState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.stateLocked(items)
	if c.told == c.rev {
		return nil
	}
	c.told = c.rev
	return st
}

// timersOf: her timers as the card lists them: the next to ring first, those that have no time now after them (one
// that waits for an occasion), each group in the order of their numbers; the first twelve, and how many more she keeps.
func timersOf(items []timers.Item) *tm.TimersState {
	items = append([]timers.Item(nil), items...)
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case a.At.IsZero() != b.At.IsZero():
			return !a.At.IsZero()
		case !a.At.Equal(b.At):
			return a.At.Before(b.At)
		}
		return a.Number < b.Number
	})
	st := &tm.TimersState{}
	for i, it := range items {
		if i == timersShown {
			st.More = uint32(len(items) - timersShown)
			break
		}
		t := &tm.Timer{Number: uint32(it.Number), What: cut(it.Text, timerWhat), ComesBack: cut(it.When, timerComesBack)}
		if !it.At.IsZero() {
			t.At = uint64(it.At.Unix())
		}
		st.Timers = append(st.Timers, t)
	}
	return st
}

// cut: s in at most n bytes, never in the middle of a letter.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// servedModel: her word of a served card's messages at Attach: of its files as her build has them. It is not the word
// a plugin's own build makes (of nina/messages.binpb and nina/bounds.options: a card she serves has no part for Nina).
func servedModel(files ...protoreflect.FileDescriptor) string {
	h := sha256.New()
	for _, f := range files {
		b, err := proto.MarshalOptions{Deterministic: true}.Marshal(protodesc.ToFileDescriptorProto(f))
		if err != nil {
			panic(err) // her own generated files
		}
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// timersModel: her word of the Timers card's messages.
func timersModel() string {
	return servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, tm.File_system_nina_timers_nina_timers_proto)
}

// serveTimers adds the card's node to her process: it answers Now, and tells the whole state after each event of her
// timers that changed what a view would show. Before the agent runs. events: her log's, from now on.
func serveTimers(a *port.Agent, items func() []timers.Item, events <-chan nlog.Event, log func(kind string, data map[string]any)) {
	node := a.Serve(port.Served{ID: timersCardID, Name: timersCardName, Version: timersCardVersion, Model: timersModel()})
	c := &timersCard{start: a.Start(timersCardID)}
	theia.OnCall(node, func(*tm.TimersNow) (*tm.TimersState, error) { return c.state(items()), nil })
	port.Tells[*tm.TimersState](a, node)
	a.Go(timersCardName+"_changes", func(ctx context.Context) error {
		c.follow(ctx, events, items, func(st *tm.TimersState) error { return node.Broadcast(st) }, log)
		return nil
	})
}

// follow tells the whole state after each event of her timers that changed what a view would show, until ctx ends.
func (c *timersCard) follow(ctx context.Context, events <-chan nlog.Event, items func() []timers.Item,
	tell func(*tm.TimersState) error, log func(kind string, data map[string]any)) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-events:
			if e.Stream != "timers" {
				continue
			}
			// her timers' lock is held while the event is written: Items waits until the change is whole
			st := c.news(items())
			if st == nil {
				continue
			}
			err := tell(st)
			d := map[string]any{"plugin": timersCardName, "revision": st.Stamp.Revision, "timers": len(st.Timers), "more": st.More}
			if err != nil { // nobody was told: a view has it by its next read
				d["error"] = err.Error()
			}
			log("plugin_served_told", d)
		}
	}
}
