// Package discreet keeps private values out of what she writes to the disk: her log (Open) and her events' file
// (Events). What a plugin was asked and what it answered is the person's: a contact's name and number, a question, a
// place. A value is written only when it is known to be harmless; everything else is HELD: "[held 14]" stands in its
// place, 14 the letters it had. The names of the fields, how it ended, the reason, the times stay.
//
// Which values of a plugin are harmless is its pack's to say (port/held.go), by the declared types of its messages.
// Most of the rows that carry them are not written by this repository but by her core and her dialogue, which are
// pinned: so they are held here, between them and the disk. Nobody inside her process gets anything else than before:
// her model, her screens and whoever follows her log have the values; only what is written does not.
package discreet

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// Words stands for a text that is held: its length alone. An empty text says that it is empty.
func Words(s string) string {
	if s == "" {
		return ""
	}
	return fmt.Sprintf("[held %d]", utf8.RuneCountInString(s))
}

// Held stands for a value that is no text and is held.
const Held = "[held]"

// plainErrors: the sentences of errors that hold nobody's words. An error that says more is known by these alone: a
// message that did not fit quotes the value.
var plainErrors = []string{
	"context deadline exceeded", "context canceled", "peer disconnected", "field longer than its fixed size",
	"ontolink: the director failed", "no module to ask", "no module to tell", "its delegate panicked", "the answer was not there in time", "its process is gone",
}

// Error: an error's words as they are written: the plain sentences found in them, and how long the whole was.
func Error(s string) string {
	var known []string
	for _, p := range plainErrors {
		if strings.Contains(s, p) {
			known = append(known, p)
		}
	}
	if len(known) == 0 || len(known) == 1 && known[0] == s {
		if len(known) == 1 {
			return s
		}
		return Words(s)
	}
	return strings.Join(known, "; ") + " " + Words(s)
}

// Fields says which values of a plugin may be written (port.Agent). of: the plugin by its name, its rules' or a
// tool's. known false: it is no plugin's.
type Fields interface {
	HeldFields(of string, values map[string]any) (held map[string]any, known bool)
	HeldText(of, text string) string // words of a plugin's port: a message as JSON, with words before it or none
}

// Keeper is what her log and her events' file ask. Until Ask is given one, every value is held.
type Keeper struct {
	fields atomic.Pointer[Fields]
	// Talk: her events' file has the words of the conversation: a test unit's alone (-log-values). Else they are held:
	// a name she was asked to call is in what the person said, and a number a plugin gave is in what she answered.
	Talk bool
}

func (k *Keeper) Ask(f Fields) { k.fields.Store(&f) }

func (k *Keeper) heldFields(of string, v map[string]any) (map[string]any, bool) {
	if f := k.fields.Load(); f != nil {
		return (*f).HeldFields(of, v)
	}
	return nil, false
}

func (k *Keeper) heldText(of, text string) string {
	if f := k.fields.Load(); f != nil {
		return (*f).HeldText(of, text)
	}
	return Words(text)
}

type set map[string]bool

func names(s string) set {
	out := set{}
	for _, n := range strings.Fields(s) {
		out[n] = true
	}
	return out
}

// hold: v with every text held but those under a name of plain. Numbers and yes-or-noes stay.
func hold(v any, name string, plain set) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = hold(e, k, plain)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = hold(e, name, plain)
		}
		return out
	case string:
		switch {
		case plain[name]:
			return x
		case name == "error" || name == "err":
			return Error(x)
		}
		return Words(x)
	}
	return v
}

// Names of what her own rows say in words of her own, not a plugin's and not a person's.
var (
	// her core's rows of a package (nina-core core/carry.go, judge.go, packages.go, pkgoing.go)
	packageRow = names(`plugin verb status verdict reason because deed class judge from role judge_role cause asked answer sha256 why
		told concluded atoms reports refused done advanced cmd for wait timer still thing deed_on_it class_on_it`)
	// a question before a deed (core/confirm.go), and what her core tells her voice (core/core.go, unsaid.go)
	askedRow = names(`id plugin tool deed class demander told concluded choice who as car source car_source why domain kind key level voice tasks`)
	// what her core tells her voice by itself in words of her own rules, her timers, her machine: no plugin's in them.
	// Every other domain's (a question before a deed, what became of one) may quote the call
	herOwn = names(`timers rules machine presence`)
	// her dialogue gate's (dialoguegate)
	gateRow = names(`turn kind tool act to by speaker outcome quote task origin id domain verb role`)
	// a tool's call of her own, in her dialogue's event
	ownCall = names(`intent act said_to status`)
)

// row: a row of her log as it is written. Only the rows that carry a plugin's values or the words of a deed come here
// (held in log.go).
func (k *Keeper) row(stream, kind, data string) string {
	d, ok := object(data)
	if !ok {
		return unread(len(data))
	}
	of, _ := d["plugin"].(string)
	var out map[string]any
	switch stream {
	case "task", "call":
		// A task can repeat anything a plugin returned. Keep the tool
		// and its status for audit, never the transcript or its arguments.
		out = hold(d, "", nil).(map[string]any)
		for _, field := range []string{"name", "role", "by", "level", "tool"} {
			if v, ok := d[field].(string); ok {
				out[field] = v
			}
		}
		if _, ok := d["args"]; ok {
			out["args"] = Held
		}
		if kind == "tool" {
			result, _ := d["result"].(string)
			status, text, _ := strings.Cut(result, ":")
			switch status {
			case "done", "ok", "pending", "refused", "failed", "unknown", "sent", "error":
				out["result"] = status + ":" + Words(text)
			}
		}
	case "ontology", "packages":
		out = hold(d, "", packageRow).(map[string]any)
		if f, is := d["frame"].(map[string]any); is {
			if h, known := k.heldFields(of, f); known {
				out["frame"] = h
			}
		}
		if t, is := d["device"].(string); is {
			if h, known := k.heldFields(of, map[string]any{"device": t}); known {
				out["device"] = h["device"]
			}
		}
		if t, is := d["text"].(string); is {
			out["text"] = k.heldText(of, t)
		}
	case "gate":
		out = hold(d, "", gateRow).(map[string]any)
		if p, is := d["proposal"].(map[string]any); is {
			tool, _ := p["tool"].(string)
			if args, is := p["args"].(map[string]any); is {
				out["proposal"].(map[string]any)["args"] = k.args(tool, args)
			}
		}
		if r, is := d["reason"].(string); is { // the gate's own word; what follows a colon may quote the call
			word, rest, _ := strings.Cut(r, ": ")
			if out["reason"] = word; rest != "" {
				out["reason"] = word + ": " + Words(rest)
			}
		}
	default:
		out = hold(d, "", askedRow).(map[string]any)
		if t, is := d["result"].(string); is {
			out["result"] = k.heldText(of, t)
		}
		if domain, _ := d["domain"].(string); stream == "view" && herOwn[domain] {
			out = d
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return unread(len(data))
	}
	return string(b)
}

// args: what a tool was asked: a plugin's by its declared types, one of her own with its texts held.
func (k *Keeper) args(tool string, args map[string]any) map[string]any {
	if h, known := k.heldFields(tool, args); known {
		return h
	}
	return hold(args, "", ownCall).(map[string]any)
}

// Events is w with a tool's values and the words of the conversation held in every event of her dialogue's.
func (k *Keeper) Events(w io.Writer) io.Writer { return &events{k, w} }

type events struct {
	k *Keeper
	w io.Writer
}

func (e *events) Write(line []byte) (int, error) {
	if _, err := e.w.Write(append([]byte(e.k.event(string(line))), '\n')); err != nil {
		return 0, err
	}
	return len(line), nil
}

func (k *Keeper) event(line string) string {
	line = strings.TrimSuffix(line, "\n")
	d, ok := object(line)
	if !ok {
		return unread(len(line))
	}
	ev, _ := d["ev"].(string)
	note, _ := d["note"].(bool)
	if k.Talk { // a test unit: the whole dialogue as it is (#37), but for a sign-in's address, code or token
		b, err := json.Marshal(signIns(d))
		if err != nil {
			return unread(len(line))
		}
		return string(b)
	}
	switch {
	case ev == "tool":
		name, _ := d["name"].(string)
		out := hold(d, "", eventRow).(map[string]any)
		if a, is := d["args"].(map[string]any); is {
			out["args"] = k.args(name, a)
		}
		if r, is := d["result"].(map[string]any); is {
			h := hold(r, "", ownCall).(map[string]any)
			if t, is := r["text"].(string); is {
				h["text"] = k.heldText(name, t)
			}
			out["result"] = h
		}
		d = out
	case note || strings.HasPrefix(ev, "note_") || ev == "card": // what her port and her core have her say, a question's words
		d = hold(d, "", eventRow).(map[string]any)
	case settingsOf[ev]:
		return line
	default:
		out := hold(d, "", talkRow).(map[string]any)
		for _, e := range []string{"err", "error", "move_err", "adopt_err"} { // of the network, a device, a model: not of a call
			if v, is := d[e]; is {
				out[e] = v
			}
		}
		d = out
	}
	b, err := json.Marshal(d)
	if err != nil {
		return unread(len(line))
	}
	return string(b)
}

// eventRow: the names in her dialogue's events whose text is the dialogue's own.
var eventRow = names(`ev name turn call id key kind level status check outcome reason act generation domain member state`)

// talkRow: the names in her dialogue's other events whose text is no word of the conversation: which model, which
// device, why. What is not named here is held, and its length stays.
var talkRow = names(`ev name names turn call id key kind level status mode why by from to floor model mind ears next engine
	label word threshold source chip config addr grpc action event voice left state instead reason vocab`)

// settingsOf: events of her own settings, with nobody's words.
var settingsOf = names(`prefs personas bubble`)

func object(s string) (d map[string]any, ok bool) {
	r := json.NewDecoder(bytes.NewReader([]byte(s)))
	r.UseNumber() // a number as it was
	return d, r.Decode(&d) == nil && d != nil
}

func unread(n int) string { return fmt.Sprintf(`{"held":%d}`, n) }

// signIn: words that are, or carry, a sign-in's secret: its page's address (whose query has the client and the
// challenge), the code it gives back, a token. Held on a test unit too: never in a log (the owner's word on #37:
// "never keys, tokens or the sign-in").
var signIn = []string{"accounts.google.com", "oauth2.googleapis.com", "/o/oauth2", "code_challenge", "client_secret",
	"refresh_token", "access_token", "id_token", "bearer ", "ya29.", "1//0", "4/0a", "gocspx-", "authorization: "}

func secret(s string) bool {
	l := strings.ToLower(s)
	for _, w := range signIn {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// signIns: v with every text that is a sign-in's secret held (Words), at any depth; the rest as it is.
func signIns(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = signIns(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = signIns(e)
		}
		return out
	case string:
		if secret(x) {
			return Words(x)
		}
	}
	return v
}
