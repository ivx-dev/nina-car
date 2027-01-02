package port

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"gopkg.in/yaml.v3"
)

// What she attends to is seen (the owner, 29 December 2026: "her tool calling and then attention should shift to cabin
// automatically"): a deed of hers that its plugin took brings that plugin's page onto the screen, whatever stood there.
// Her model does nothing for it. Which page and whether at all is the plugin's to say, in its plugin.yaml (Attention);
// whether it may come up now is the screen's (a hand that came after the words, typing, a call), and its log says so.
// A read brings nothing, nor a deed that was refused or failed.

// screenAttend: the message of the car's screen that takes it. The plugin whose interface has an operation with this
// request is told; an older one has none, and then nothing follows a deed.
const screenAttend = "system_screen.ScreenAttend"

// Attention is `attention:` of a plugin.yaml: what the screen shows of the plugin after a deed of hers. Without it every
// deed brings the plugin's page as it stands.
//
//	attention: none                      # no deed of it does: what it does is heard, or goes on behind the rest
//	attention:
//	  boot_open: doors                   # the node of its menu, by its path
//	  radio_next: none                   # this one does not
//	  seat_warm: {seat: {driver: seats/driver, passenger: seats/passenger}}   # the node by what a field of the call says
//
// It is in plugin.yaml, which has room for keys she does not know, and not in nina/tools.yaml, which has not: a plugin
// that says it is still taken by a Nina from before. So a fault in it never refuses the plugin: that deed brings the page.
type Attention struct {
	none  bool
	tools map[string]attends
	wrong []string // what of it is no sentence, for her log
}

type attends struct {
	none bool
	node string
	by   string // the call's field that says which of nodes; "" node alone
	at   map[string]string
}

const attendsNone = "none"

func (a *Attention) UnmarshalYAML(n *yaml.Node) error {
	*a = Attention{tools: map[string]attends{}}
	if n.Kind == yaml.ScalarNode {
		if a.none = n.Value == attendsNone; !a.none {
			a.wrong = append(a.wrong, fmt.Sprintf("%q is not `none`, nor is it a list of tools", n.Value))
		}
		return nil
	}
	tools := map[string]yaml.Node{}
	if err := n.Decode(&tools); err != nil {
		a.wrong = append(a.wrong, err.Error())
		return nil
	}
	for name, y := range tools {
		if y.Kind == yaml.ScalarNode {
			a.tools[name] = attends{none: y.Value == attendsNone, node: y.Value}
			continue
		}
		by := map[string]map[string]string{}
		if err := y.Decode(&by); err != nil || len(by) != 1 {
			a.wrong = append(a.wrong, name+": it is `none`, a node's path, or one field of the call with a path for each of its values")
			continue
		}
		for field, at := range by {
			a.tools[name] = attends{by: field, at: at}
		}
	}
	return nil
}

// faults: what of it is no sentence, and the tools it names that are no deed of the plugin's.
func (a Attention) faults(p *Pack) []string {
	out := slices.Clone(a.wrong)
	for _, name := range slices.Sorted(maps.Keys(a.tools)) {
		if t := p.byName[name]; t == nil || t.Read {
			out = append(out, "attention: "+name+" is no deed of it")
		}
	}
	return out
}

// of: the node that a deed of this tool brings ("" the plugin's page as it stands), or that it brings nothing.
func (a Attention) of(tool string, args map[string]any) (node string, none bool) {
	x, said := a.tools[tool]
	switch {
	case !said:
		return "", a.none
	case x.none:
		return "", true
	case x.by != "":
		return x.at[fmt.Sprint(args[x.by])], false
	}
	return x.node, false
}

// attendOf: the operation of a plugin's own interface that takes her attention; none of it: Request is nil.
func attendOf(set *descriptorpb.FileDescriptorSet, find func(protoreflect.FullName) protoreflect.MessageDescriptor) Op {
	for _, s := range set.File[len(set.File)-1].Service {
		for _, m := range s.Method {
			if m.GetInputType() != "."+screenAttend {
				continue
			}
			if op := (Op{find(screenAttend), find(protoreflect.FullName(strings.TrimPrefix(m.GetOutputType(), ".")))}); op.Request != nil && op.Reply != nil {
				return op
			}
		}
	}
	return Op{}
}

// attendWait: for the screen's answer. It gives itself 1.2 s to come to it, and one asked before may be under way.
const attendWait = 4 * time.Second

// attend: a deed of this plugin was taken. It never waits, and the deed's answer does not wait for it.
func (l *life) attend(t *Tool, args map[string]any) {
	a := l.a
	if a.ofAStep(t.Name) { // nobody spoke: what is on the screen stays there
		return
	}
	node, none := l.inst.Attention.of(t.Name, args)
	if none {
		a.attention(l.inst.Name, node, t.Name, "the plugin says that this deed brings nothing")
		return
	}
	a.mu.Lock()
	var to *life
	screen := false // one that takes it is installed
	for _, p := range a.plugins {
		if p.pack.Attend.Request != nil {
			screen, to = true, p.live
		}
	}
	ago := time.Duration(0)
	if !a.spoke.IsZero() {
		ago = time.Since(a.spoke)
	}
	a.mu.Unlock()
	switch {
	case to == l: // the screen's own deeds are what is seen
		return
	case to == nil:
		if screen { // on a desk without one there is nothing to say
			a.attention(l.inst.Name, node, t.Name, "the screen is not there just now")
		}
		return
	}
	// one after the other, in the order of the deeds: of two in a turn the last one stays
	a.mu.Lock()
	before, done := a.attended, make(chan struct{})
	a.attended = done
	a.mu.Unlock()
	go func() {
		defer close(done)
		if before != nil {
			<-before
		}
		ctx, cancel := context.WithTimeout(to.ctx, attendWait)
		defer cancel()
		rep := dynamicpb.NewMessage(to.pack.Attend.Reply)
		if err := to.ask(ctx, attendRequest(to.pack.Attend.Request, l.inst.Name, node, t.Name, ago), rep); err != nil {
			a.attention(l.inst.Name, node, t.Name, "the screen did not answer: "+says(err))
		} // else its own log has the line: that it came up, or why it stays as it is
	}()
}

func attendRequest(d protoreflect.MessageDescriptor, app, node, cause string, ago time.Duration) proto.Message {
	m := dynamicpb.NewMessage(d)
	put := func(name string, v protoreflect.Value) {
		if f := d.Fields().ByName(protoreflect.Name(name)); f != nil {
			m.Set(f, v)
		}
	}
	put("app", protoreflect.ValueOfString(app))
	put("view", protoreflect.ValueOfString(node))
	put("cause", protoreflect.ValueOfString(cause))
	put("spoken_ms", protoreflect.ValueOfUint32(uint32(min(max(ago, 0), time.Hour).Milliseconds())))
	return m
}

// attention: a line of her node's log for a deed that brings nothing onto the screen, with why.
func (a *Agent) attention(plugin, node, tool, why string) {
	if a.calls != nil {
		a.calls.Log(context.Background(), slog.LevelInfo, "attention stays", "plugin", plugin, "node", node, "tool", tool, "why", why)
	}
}

// Heard follows her dialogue's events for one thing: when the person last said or typed something to her, so that the
// screen can tell whether a hand on it came after that. A turn's words ended after_end_ms before its event.
func (a *Agent) Heard(e map[string]any) {
	if note, _ := e["note"].(bool); note || e["ev"] != "turn" {
		return
	}
	ago := min(max(millis(e["after_end_ms"]), 0), time.Minute.Milliseconds())
	a.mu.Lock()
	a.spoke = time.Now().Add(-time.Duration(ago) * time.Millisecond)
	a.mu.Unlock()
}

func millis(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	}
	return 0
}
