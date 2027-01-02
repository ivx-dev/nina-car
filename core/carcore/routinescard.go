package carcore

import (
	"context"
	"strings"
	"sync"

	theia "github.com/perotheia/theia/go"
	"google.golang.org/protobuf/proto"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/routines"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_routines"
)

// Her routines on the car's screen, a page of Agenda's: Nina Live's own list, as her timers are (timerscard.go). The
// model is system.nina_routines (ivx manifests/nina_routines.art): the state told whole at each change, and one operation
// that changes something, the person's hand on a routine's switch or on Remove. Her routines' own rules answer it, as
// they answer the same words. A routine is made and changed by voice alone.

// The ledger's id, the name and version IVI Core has installed, and the model's bounds (max_count; max_size, whose last
// byte is the C side's end).
const (
	routinesCardID      = 14
	routinesCardName    = "routines"
	routinesCardVersion = "0.1.0"
	routinesShown       = 12
	routineName         = 63 // and its id
	routineWhen         = 95
	routineWhat         = 159
)

// routinesCard: the state as it was last given and its number, which goes up when what a view would show changed.
type routinesCard struct {
	start string
	items func() []routines.Item
	mu    sync.Mutex
	rev   uint64
	last  *nr.RoutinesState // without its stamp
	told  uint64            // the number of the last state that was told
}

func (c *routinesCard) state() *nr.RoutinesState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked()
}

func (c *routinesCard) stateLocked() *nr.RoutinesState {
	now := routinesOf(c.items())
	if c.last == nil || !proto.Equal(c.last, now) {
		c.rev++
		c.last = now
	}
	out := proto.Clone(c.last).(*nr.RoutinesState)
	out.Stamp = &ivx.PluginStamp{Start: c.start, Revision: c.rev}
	return out
}

// news: the state to tell, or nil when the last one told is still what there is.
func (c *routinesCard) news() *nr.RoutinesState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.stateLocked()
	if c.told == c.rev {
		return nil
	}
	c.told = c.rev
	return st
}

// routinesOf: the first twelve as her core lists them, and how many more she keeps.
func routinesOf(items []routines.Item) *nr.RoutinesState {
	st := &nr.RoutinesState{}
	for i, it := range items {
		if i == routinesShown {
			st.More = uint32(len(items) - routinesShown)
			break
		}
		r := &nr.Routine{Id: cut(it.ID, routineName), Name: cut(it.Name, routineName), When: cut(it.When, routineWhen), What: cut(it.Text, routineWhat), On: it.On}
		if !it.Last.IsZero() {
			r.Last = uint64(it.Last.Unix())
		}
		st.Routines = append(st.Routines, r)
	}
	return st
}

// items: her routines as the car's page has them: what each does in the car's words (words), not by her tools' names.
func (r *routineSteps) items() []routines.Item {
	does := map[string]string{}
	for _, d := range r.k.Routines.Defs() {
		does[d.ID] = r.words(d)
	}
	items := r.k.Routines.Items()
	for i := range items {
		items[i].Text = does[items[i].ID]
	}
	return items
}

// pressed: the person's hand on one of them: her rules' answer. The id is the one the page was given, cut to its size.
func (c *routinesCard) pressed(m *nr.RoutinePressed, button func(arg string) (metishome.Outcome, error)) *nr.RoutineAnswer {
	verb := map[nr.RoutinePress]string{nr.RoutinePress_RoutinePress_ROUTINE_ON: "on", nr.RoutinePress_RoutinePress_ROUTINE_OFF: "off",
		nr.RoutinePress_RoutinePress_ROUTINE_FORGET: "forget"}[m.GetPress()]
	for _, it := range c.items() {
		if verb == "" || cut(it.ID, routineName) != m.GetId() {
			continue
		}
		if _, err := button(verb + " " + it.ID); err != nil {
			return &nr.RoutineAnswer{Why: cut(strings.TrimSpace(err.Error()), routineWhat)}
		}
		return &nr.RoutineAnswer{Done: true}
	}
	return &nr.RoutineAnswer{Why: "I don't keep that routine any more."}
}

func routinesModel() string {
	return servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, nr.File_system_nina_routines_nina_routines_proto)
}

// serveRoutines adds the card's node to her process. Before the agent runs. events: her log's, from now on.
func serveRoutines(a *port.Agent, items func() []routines.Item, button func(arg string) (metishome.Outcome, error), events <-chan nlog.Event,
	log func(kind string, data map[string]any)) {
	node := a.Serve(port.Served{ID: routinesCardID, Name: routinesCardName, Version: routinesCardVersion, Model: routinesModel()})
	c := &routinesCard{start: a.Start(routinesCardID), items: items}
	theia.OnCall(node, func(*nr.RoutinesNow) (*nr.RoutinesState, error) { return c.state(), nil })
	theia.OnCall(node, func(m *nr.RoutinePressed) (*nr.RoutineAnswer, error) {
		answer := c.pressed(m, button)
		log("routine_pressed", map[string]any{"press": m.GetPress().String(), "done": answer.Done}) // which one is the person's
		return answer, nil
	})
	port.Tells[*nr.RoutinesState](a, node)
	a.Go(routinesCardName+"_changes", func(ctx context.Context) error {
		c.follow(ctx, events, func(st *nr.RoutinesState) error { return node.Broadcast(st) }, log)
		return nil
	})
}

// follow tells the whole state after each event of her routines that changed what a view would show, until ctx ends.
func (c *routinesCard) follow(ctx context.Context, events <-chan nlog.Event, tell func(*nr.RoutinesState) error, log func(kind string, data map[string]any)) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-events:
			if e.Stream != routines.Owner {
				continue
			}
			st := c.news() // her routines' lock is held while the event is written: their list waits until the change is whole
			if st == nil {
				continue
			}
			err := tell(st)
			d := map[string]any{"plugin": routinesCardName, "revision": st.Stamp.Revision, "routines": len(st.Routines), "more": st.More}
			if err != nil { // nobody was told: a view has it by its next read
				d["error"] = err.Error()
			}
			log("plugin_served_told", d)
		}
	}
}
