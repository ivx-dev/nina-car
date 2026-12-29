package port

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// Gate is her dialogue gate around the car's tools (nina-core dialoguegate), as it stands around her own in Nina Live:
// the one interpreter of the person's words names, with each call, what the turn was (act), to whom it was said
// (said_to) and the words it is about (evidence). A deed is judged whole: it belongs to a person's turn, its words were
// said in it, one quote carries one deed, once; what the turn was and where that reading comes from then go to her
// director with the deed (nina-core carry.go). A read has its addressee alone. Before it (revisor, s-9421bfa0 step 4,
// finding 2) every call her model made was the owner's plain request: "what is Radio Paradise?" could play it.
type Gate struct {
	G     *dialoguegate.Gate
	asked sync.Map // the asked reads by name (VoiceTool.Asked): judged with their act, and no deed all the same
}

// NewGate: a gate that refuses what it does not commit. rec: its claims and verdicts, for her log (stream "gate").
// noDeed: which calls of a tool that can ask are reads all the same (Core.NoDeed: an intent of one of her own cards
// that only lists): they take no quote, so the same words may carry a request. A plugin's read never comes that far:
// it is not judged as a deed at all (Tool).
func NewGate(rec dialoguegate.Recorder, noDeed func(tool string, args map[string]any) bool) *Gate {
	x := &Gate{G: dialoguegate.New(true, rec)}
	x.G.NoDeed = func(tool string, args map[string]any) bool {
		_, asked := x.asked.Load(tool)
		return asked || noDeed != nil && noDeed(tool, args)
	}
	return x
}

// Tool puts the gate in front of one tool. → its declaration's parameters with the gate's arguments, and its function:
// the result says what became of the call (core.SaysWhatBecame), the gate's own refusals too.
func (x *Gate) Tool(t VoiceTool) (parameters map[string]any, call dialoguegate.ToolFunc) {
	plain := func(ctx context.Context, args map[string]any) map[string]any {
		status, text := t.Call(ctx, args)
		return map[string]any{"status": status, "text": text}
	}
	if x == nil {
		return t.Parameters, plain
	}
	if !t.Read { // a deed: the values its parameters enumerate are words a person may name its thing by (LL-01)
		x.G.Declare(t.Name, t.Parameters)
	}
	gated := x.G.Wrap(t.Name, plain)
	switch {
	case t.Read && t.Asked: // judged as a call of the turn, made only on a question or a request (askedOnly)
		x.asked.Store(t.Name, true)
		gated = x.G.Wrap(t.Name, askedOnly(plain))
	case t.Read:
		gated = x.G.Addressed(t.Name, plain)
	}
	return gateArguments(t.Parameters, !t.Read || t.Asked), func(ctx context.Context, args map[string]any) map[string]any {
		return core.SaysWhatBecame(gated(ctx, args))
	}
}

// askedOnly: an asked read is made on the person's question or request alone; on a remark it tells her voice why not
// (Nina Live's app/gate.go, the same words).
func askedOnly(f dialoguegate.ToolFunc) dialoguegate.ToolFunc {
	return func(ctx context.Context, args map[string]any) map[string]any {
		if force := dialoguegate.Force(ctx); force != "" && force != dialoguegate.Request && force != dialoguegate.Question {
			return map[string]any{"status": "refused", "text": notLookedUp}
		}
		return f(ctx, args)
	}
}

// notLookedUp: what a refused asked read tells her voice.
const notLookedUp = "Not looked up: the person asked nothing to be looked up (they told you something, or only talked). " +
	"Answer them in your own words, from what you know and what they said; bring nothing from outside into it."

// gateArguments: a tool's parameters with the gate's own beside them: said_to on every tool; act, evidence and also on
// one that asks for something. What they mean is told once, in her charter (nina-core prompts.Acts), not on each tool.
func gateArguments(schema map[string]any, deed bool) map[string]any {
	out := maps.Clone(schema)
	if out == nil {
		out = map[string]any{"type": "object"}
	}
	props := map[string]any{}
	if p, ok := out["properties"].(map[string]any); ok {
		props = maps.Clone(p)
	}
	var required []any
	switch r := out["required"].(type) {
	case []any:
		required = slices.Clone(r)
	case []string:
		for _, s := range r {
			required = append(required, s)
		}
	}
	add := func(name string, must bool, p map[string]any) {
		if _, has := props[name]; has { // the tool's own field of that name is the tool's
			return
		}
		props[name] = p
		if must {
			required = append(required, name)
		}
	}
	if deed {
		add("act", true, map[string]any{"type": "string", "enum": dialoguegate.Forces, "description": "what the person's turn was, for this call (Acts)"})
	}
	add(dialoguegate.SaidTo, true, map[string]any{"type": "string", "enum": dialoguegate.Addressees, "description": "whom the person said the turn to (Acts)"})
	if deed {
		add("evidence", true, map[string]any{"type": "string", "description": "their words this call is about, quoted exactly (Acts)"})
		add("also", false, map[string]any{"type": "array", "items": map[string]any{"type": "string"},
			"description": "any other step their words name that this call does not do (Acts)"})
	}
	out["properties"] = props
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}
