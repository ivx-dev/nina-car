package port

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/nina-ai-dev/nina-core/dialoguegate"

	"github.com/nina-ai-dev/nina-car/core/carcore/discreet"
)

// What of a plugin's values may be written to a log. A field is known by its name, wherever in the plugin's messages it
// stands, and by the types it is declared with: an enum's value, a yes or no and a whole number (a count, a time) are
// written; a text, a number with a fraction (a coordinate) and what no message declares are held (discreet). A name
// that is a text in one message is held in all.
//
// log.yaml (optional, beside tools.yaml) says otherwise, by the names of fields:
//
//	open: [station, genre]    # nobody's: written as they are
//	held: [device_number]     # a whole number, a yes or no or an enum that is somebody's all the same
//
// A file of its own and no key of tools.yaml, as answers.yaml is: a Nina that does not know it does not open it, the
// pack's form is not raised, and the model's word that the node says does not cover it. Nobody needs it to be safe.
type logFile struct {
	Open []string `yaml:"open"`
	Held []string `yaml:"held"`
}

// logField: how the values of one field name are written.
type logField struct {
	kind  byte // 'e' an enum, 'b' a yes or no, 'n' a whole number, 't' held
	names map[string]bool
}

// readLog: the field names of every message her port sends or gets, and log.yaml's word on them.
func (p *Pack) readLog(file string) (why []error) {
	p.logs = map[string]logField{}
	seen := map[protoreflect.FullName]bool{}
	var walk func(protoreflect.MessageDescriptor)
	walk = func(m protoreflect.MessageDescriptor) {
		if m == nil || seen[m.FullName()] {
			return
		}
		seen[m.FullName()] = true
		for i := range m.Fields().Len() {
			f := m.Fields().Get(i)
			if f.Message() != nil {
				walk(f.Message())
				continue
			}
			x := logField{kind: 't'}
			switch {
			case f.Enum() != nil:
				x = logField{kind: 'e', names: map[string]bool{}}
				for j := range f.Enum().Values().Len() {
					v := f.Enum().Values().Get(j)
					x.names[valueName(f.Enum(), v)], x.names[string(v.Name())] = true, true
				}
			case f.Kind() == protoreflect.BoolKind:
				x.kind = 'b'
			case number(f.Kind()) && f.Kind() != protoreflect.FloatKind && f.Kind() != protoreflect.DoubleKind:
				x.kind = 'n'
			}
			name := string(f.Name())
			if was, there := p.logs[name]; there {
				if was.kind != x.kind {
					x = logField{kind: 't'}
				} else {
					maps.Copy(x.names, was.names)
				}
			}
			p.logs[name] = x
		}
	}
	for _, o := range append([]Op{p.State}, ops(p.Tools)...) {
		walk(o.Request)
		walk(o.Reply)
	}
	var y logFile
	err := strict(file, &y)
	if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, io.EOF) {
		return []error{err}
	}
	p.open, p.held = map[string]bool{}, map[string]bool{}
	for key, l := range map[string]struct {
		names []string
		in    map[string]bool
	}{"open": {y.Open, p.open}, "held": {y.Held, p.held}} {
		for _, n := range l.names {
			if _, there := p.logs[n]; !there {
				why = append(why, fmt.Errorf("log.yaml: %s: no message of its tools has a field %q", key, n))
			}
			l.in[n] = true
		}
	}
	for n := range p.open {
		if p.held[n] {
			why = append(why, fmt.Errorf("log.yaml: %s is both open and held", n))
		}
	}
	// what stands in a call beside the plugin's fields: her core's and her dialogue gate's own words, as far as known
	word := func(name string, values []string) {
		if _, own := p.logs[name]; own {
			return
		}
		x := logField{kind: 'e', names: map[string]bool{}}
		for _, v := range values {
			x.names[v] = true
		}
		p.logs[name] = x
	}
	word("act", dialoguegate.Forces)
	word("force", dialoguegate.Forces)
	word(dialoguegate.SaidTo, dialoguegate.Addressees)
	word("intent", slices.Collect(maps.Keys(p.Verbs)))
	return why
}

func ops(tools []*Tool) (out []Op) {
	for _, t := range tools {
		out = append(out, t.Op)
	}
	return out
}

// heldField: a field whose value is a place, a secret, an account's address or a telephone's number: held even where
// values are written, and held as a whole number too, unless log.yaml says that it is open.
var heldField = regexp.MustCompile(`(?i)address|location|latitude|longitude|^lat$|^lon$|^lng$|coord|destination|route|place|street|city|` +
	`postcode|zip|where|password|passphrase|secret|token|key|pin$|otp|code$|credential|cookie|e?mail|account|login|username|phone|number`)

// forLog: a value of the field name as it is written. p nil: a plugin's that is not known any more: all is held.
// values: a test unit's (Config.LogValues): only what log.yaml or heldField names is held. v is JSON's (asJSON).
func (p *Pack) forLog(name string, v any, values bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = p.forLog(k, e, values)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = p.forLog(name, e, values)
		}
		return out
	}
	text, isText := v.(string)
	if v == nil || isText && text == "" {
		return v
	}
	hold := func() any {
		if isText {
			return discreet.Words(text)
		}
		return discreet.Held
	}
	var f logField
	if p != nil {
		if name == "device" && p.Things != nil { // her link's word for which thing: the thing's key
			name = string(p.Things.Key.Name())
		}
		switch f = p.logs[name]; {
		case p.held[name]:
			return hold()
		case p.open[name]:
			return v
		}
	}
	said := fmt.Sprint(v)
	switch f.kind {
	case 'e':
		if f.names[said] {
			return v
		}
	case 'b':
		if said == "true" || said == "false" {
			return v
		}
	case 'n':
		if _, err := strconv.ParseInt(said, 10, 64); err == nil && !heldField.MatchString(name) {
			return v
		}
	}
	switch {
	case isText && linkSays[text]: // of the plugin's service: her port's own sentence
		return v
	case !values || heldField.MatchString(name):
		return hold()
	case isText && utf8.RuneCountInString(text) > 200:
		return string([]rune(text)[:200]) + "…"
	}
	return v
}

// asJSON: args as JSON has them, a number as it was written.
func asJSON(args map[string]any) map[string]any {
	b, err := json.Marshal(args)
	if err != nil {
		return nil
	}
	out, _, _ := firstObject(string(b))
	return out
}

func firstObject(s string) (out map[string]any, rest string, ok bool) {
	d := json.NewDecoder(bytes.NewReader([]byte(s)))
	d.UseNumber()
	if d.Decode(&out) != nil || out == nil {
		return nil, "", false
	}
	return out, s[d.InputOffset():], true
}

// What her port says of a deed in words of its own, before the plugin's state or without it: a log may have them.
const (
	saysNoAnswer  = "it does not answer"
	saysOvertaken = "overtaken by somebody's own act:"
	saysUnseen    = "whether it came about cannot be seen:"
	saysUnderWay  = "it is still under way, and may yet happen"
	saysNoDeed    = "it has no such deed"
)

func aside(text string) string {
	switch text = strings.TrimSpace(text); text {
	case saysNoAnswer, saysOvertaken, saysUnseen, saysUnderWay, saysNoDeed:
		return text
	}
	return discreet.Words(text)
}

// textForLog: words of her port as they are written: a message as JSON by its fields, words beside it held.
func (p *Pack) textForLog(text string, values bool) string {
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		if o, rest, ok := firstObject(text[i:]); ok {
			b, err := json.Marshal(p.forLog("", o, values))
			if err != nil {
				break
			}
			return strings.TrimSpace(aside(text[:i]) + " " + string(b) + " " + aside(rest))
		}
	}
	return aside(text)
}

// message: a message of the plugin's as her log has it.
func (l *life) message(m protoreflect.Message) string {
	return l.pack.textForLog(l.pack.Words(m), l.a.cfg.LogValues)
}

// keys: her log's words for the plugin's things.
func (l *life) keys(things []string) []string {
	out := make([]string, len(things))
	for i, k := range things {
		out[i] = fmt.Sprint(l.pack.forLog("device", k, l.a.cfg.LogValues))
	}
	return out
}

// packs: what her log knows each plugin's fields by: its name, its rules' and its tools'. Read with no lock of hers: a
// row is written while one may be held.
type packs map[string]*Pack

func (a *Agent) packOf(of string) (p *Pack, known bool) {
	if all := a.logs.Load(); all != nil {
		p, known = (*all)[of]
	}
	return p, known
}

// known, with mu held: a plugin was read, anew perhaps. What its older pack named stays known, and is all held.
func (a *Agent) known(i Installed, pack *Pack) {
	all := packs{}
	if was := a.logs.Load(); was != nil {
		maps.Copy(all, *was)
	}
	if old := all[i.Name]; old != nil {
		for n, p := range all {
			if p == old {
				all[n] = nil
			}
		}
	}
	all[i.Name], all[i.Rules()] = pack, pack
	for _, t := range pack.Tools {
		all[t.Name] = pack
	}
	a.logs.Store(&all)
}

// HeldFields and HeldText: what her log and her events' file ask (discreet.Fields).
func (a *Agent) HeldFields(of string, values map[string]any) (map[string]any, bool) {
	p, known := a.packOf(of)
	if !known {
		return nil, false
	}
	out, _ := p.forLog("", asJSON(values), a.cfg.LogValues).(map[string]any)
	return out, true
}

func (a *Agent) HeldText(of, text string) string {
	p, _ := a.packOf(of)
	return p.textForLog(text, a.cfg.LogValues)
}
