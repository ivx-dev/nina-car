package port

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/nina-ai-dev/nina-core/core"
)

// intents.go: what a person can ask of a thing a plugin shows, in one press or by voice (ivx-hmi protocol/INTENTS.md).
// An INTENT is an action on a subject. The subject is what is before the person (a news story, a fault, a way): a class
// of her ontology, and an id by which its provider is asked for it again. The action is one of the plugin's own: a
// deed of her ontology, and the sentence she is given as the person's. Both are the signed manifest's (plugin.yaml,
// `intents:`), read here from the installed folder: what a page says at run time is a name and an id, no more.

// Intents is plugin.yaml's `intents:`.
type Intents struct {
	Page     string             `yaml:"page"` // the subject its page has while it shows nothing finer; "" none
	Subjects map[string]Subject `yaml:"subjects"`
	Actions  []Action           `yaml:"actions"`
}

// Subject is a kind of thing a person has before them on the plugin's card or page.
type Subject struct {
	Class string `yaml:"class"` // of her ontology: what her rules know it as
	Words string `yaml:"words"` // what it is, in a few words: "a news story"
	// Read: the tool of hers that reads one again, by its id in the field By. None: the subject is the plugin's own,
	// there is one, and it has no id.
	Read string `yaml:"read"`
	By   string `yaml:"by"`
	// Address: the answer's field that another plugin's deed names it by (an entry's place, for a way there): a path
	// of fields. None: its id.
	Address string `yaml:"address"`
	// Typed: the subject is what the person typed in the plugin's own field, at most so many characters.
	Typed int `yaml:"typed"`
}

// Action is one thing to be asked of a subject.
type Action struct {
	ID    string   `yaml:"id"`
	On    []string `yaml:"of"`    // the subjects it is an action of
	Label string   `yaml:"label"` // of its button
	Deed  string   `yaml:"deed"`  // of her ontology: it fits the subject's class, or her rules do not take it by voice
	Say   string   `yaml:"say"`   // what the press says to her, as the person
	// May: the tools that this word of the person's is enough for, beside what only reads. Any other deed is asked of
	// them first, and a read that is made only when asked for is not made.
	May []string `yaml:"may"`
	// Needs: tools without which it is nothing (another plugin's): its button is not there, and she does not have it.
	Needs []string `yaml:"needs"`
}

const (
	mostActions  = 8
	mostSubjects = 8
	mostTyped    = 200
)

var (
	intentName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	toolName   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	// SubjectID: an id as a page may send it. Never a sentence: no space, no quote, no control character.
	SubjectID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,63}$`)
	fieldPath = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){0,3}$`)
)

func shortText(s string, most int) bool {
	return s != "" && s == strings.TrimSpace(s) && utf8.ValidString(s) && utf8.RuneCountInString(s) <= most &&
		!strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// fault: what is wrong with them, "" nothing. IVI Core finds the same (ivx-hmi ivi-core/Intents.cpp), and it costs the plugin these alone.
func (n *Intents) fault() string {
	if len(n.Actions) == 0 || len(n.Actions) > mostActions || len(n.Subjects) == 0 || len(n.Subjects) > mostSubjects {
		return fmt.Sprintf("1 to %d subjects and 1 to %d actions", mostSubjects, mostActions)
	}
	for name, s := range n.Subjects {
		switch {
		case !intentName.MatchString(name) || !intentName.MatchString(s.Class):
			return "subjects: " + name + ": a name and a class of small letters"
		case !shortText(s.Words, 60):
			return "subjects: " + name + ": words: at most 60 characters in one line"
		case (s.Read == "") != (s.By == "") || s.Read != "" && (!toolName.MatchString(s.Read) || !toolName.MatchString(s.By)):
			return "subjects: " + name + ": read and by come together"
		case s.Address != "" && (s.Read == "" || !fieldPath.MatchString(s.Address)):
			return "subjects: " + name + ": address is a field of what read answers"
		case s.Typed < 0 || s.Typed > mostTyped || s.Typed > 0 && s.Read != "":
			return fmt.Sprintf("subjects: %s: typed: 1 to %d, and nothing reads it", name, mostTyped)
		}
	}
	if n.Page != "" {
		if s, ok := n.Subjects[n.Page]; !ok || s.Read != "" || s.Typed != 0 {
			return "page: a subject that has no id"
		}
	}
	seen := map[string]bool{}
	for _, a := range n.Actions {
		switch {
		case !intentName.MatchString(a.ID) || seen[a.ID]:
			return "actions: an id of small letters, once: " + a.ID
		case !shortText(a.Label, 24):
			return "actions: " + a.ID + ": label: at most 24 characters"
		case !intentName.MatchString(a.Deed):
			return "actions: " + a.ID + ": deed: a deed of her ontology"
		case !shortText(a.Say, 120) || strings.HasPrefix(a.Say, "/"):
			return "actions: " + a.ID + ": say: one sentence, at most 120 characters"
		case len(a.On) == 0 || slices.ContainsFunc(a.On, func(s string) bool { _, ok := n.Subjects[s]; return !ok }):
			return "actions: " + a.ID + ": of: subjects of this plugin"
		case len(a.May) > 8 || len(a.Needs) > 8 || slices.ContainsFunc(append(slices.Clone(a.May), a.Needs...), func(t string) bool { return !toolName.MatchString(t) }):
			return "actions: " + a.ID + ": may and needs: at most 8 tools each"
		}
		seen[a.ID] = true
	}
	return ""
}

// Action of this name, nil when there is none.
func (n *Intents) Action(id string) *Action {
	for i := range n.Actions {
		if n.Actions[i].ID == id {
			return &n.Actions[i]
		}
	}
	return nil
}

// Of: the actions of a subject, in the manifest's order.
func (n *Intents) Of(subject string) (out []Action) {
	for _, a := range n.Actions {
		if slices.Contains(a.On, subject) {
			out = append(out, a)
		}
	}
	return out
}

// Lacks: the actions, PLUGIN.ACTION, that a tool they need is not there for: the plugin that has it is not installed,
// is switched off, or its process is not there.
func (a *Agent) Lacks() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []string{}
	for _, p := range a.plugins {
		if p.inst.Intents == nil {
			continue
		}
		for _, act := range p.inst.Intents.Actions {
			if slices.ContainsFunc(act.Needs, func(t string) bool {
				has := a.byTool[t]
				return has == nil || has.live == nil || slices.Contains(a.off, has.inst.Name)
			}) {
				out = append(out, p.inst.Name+"."+act.ID)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Showing is the installed plugin of this name, as she has it, when it has intents.
func (a *Agent) Showing(name string) (Installed, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.plugins {
		if p.inst.Name == name && p.inst.Intents != nil {
			return p.inst, true
		}
	}
	return Installed{}, false
}

// subjectWait: how long a subject may take to be read again; a finger waits for it.
const subjectWait = 1500 * time.Millisecond

// ReadSubject asks the plugin for one of its things again, by its id: what it is now, in the plugin's words, and what
// a deed of another plugin names it by. core.ErrGone: it answered, and has no such thing. Any other error: it could
// not be asked now.
func (a *Agent) ReadSubject(ctx context.Context, name string, s Subject, id string) (words, address string, err error) {
	a.mu.Lock()
	var l *life
	for _, p := range a.plugins {
		if p.inst.Name == name {
			l = p.live
		}
	}
	a.mu.Unlock()
	if l == nil {
		return "", "", fmt.Errorf("%s is not running", name)
	}
	t := l.pack.byName[s.Read]
	if t == nil || !t.Read {
		return "", "", fmt.Errorf("%s has no tool %s that only reads", name, s.Read)
	}
	req, err := l.pack.Request(t, map[string]any{s.By: id})
	if err != nil {
		return "", "", err
	}
	ctx, cancel := context.WithTimeout(ctx, subjectWait)
	defer cancel()
	rep := dynamicpb.NewMessage(t.Op.Reply)
	began := time.Now()
	err = l.answer(ctx, t, req, rep)
	l.a.log("read", map[string]any{"plugin": name, "tool": t.Name, "class": s.Class, "request": l.message(req.ProtoReflect()), "error": says(err), "ms": time.Since(began).Milliseconds(), "for": "a subject"})
	if err != nil {
		return "", "", fmt.Errorf("%s did not answer", name)
	}
	if r := t.Op.Reply.Fields().ByName("reason"); r != nil && r.Enum() != nil {
		switch why := enumName(r.Enum(), rep.Get(r).Enum()); {
		case strings.HasSuffix(why, "NO_SUCH"):
			return "", "", fmt.Errorf("%w: %s has it no more", core.ErrGone, name)
		case why != reasonOK:
			return "", "", fmt.Errorf("%s cannot read it now (%s)", name, why)
		}
	}
	address = id
	if s.Address != "" {
		if address = at(rep, s.Address); address == "" {
			return "", "", fmt.Errorf("%w: it has no %s", core.ErrGone, s.Address)
		}
	}
	return l.pack.Words(rep), address, nil
}

// at: the text at a path of fields; of a repeated field its first.
func at(m protoreflect.Message, path string) string {
	for {
		name, rest, more := strings.Cut(path, ".")
		f := m.Descriptor().Fields().ByName(protoreflect.Name(name))
		if f == nil || !m.Has(f) {
			return ""
		}
		v := m.Get(f)
		if f.IsList() {
			v = v.List().Get(0)
		}
		if !more {
			if f.Kind() != protoreflect.StringKind {
				return ""
			}
			return v.String()
		}
		if f.Message() == nil {
			return ""
		}
		m, path = v.Message(), rest
	}
}

// fillIt: a call whose arguments say "it" (core.It: the words named the deed and no thing): each filled with what is
// before them, as Config.Meant has it from her rules, or what she is to say instead. A call without it is as it was.
func (a *Agent) fillIt(l *life, t *Tool, args map[string]any) (map[string]any, string) {
	var its []string
	for k, v := range args {
		if s, ok := v.(string); ok && strings.EqualFold(strings.TrimSpace(s), core.It) && !slices.Contains(hers, k) {
			its = append(its, k)
		}
	}
	if len(its) == 0 || a.cfg.Meant == nil {
		return args, ""
	}
	deed := "tell"
	if !t.Read {
		named := maps.Clone(args) // "it" names no thing: what the deed is on is asked below
		for _, k := range its {
			delete(named, k)
		}
		d, _, ok := l.deedOf(t, named)
		if !ok {
			return nil, "Not done: nothing here can tell what \"it\" is. Ask the person what they mean, then call again with that."
		}
		deed = d
	}
	e, ask := a.cfg.Meant(deed)
	if ask != "" {
		return nil, ask
	}
	with := e.Address
	if e.Skill == l.inst.Name { // its own thing: by its own id
		with = e.ID
	}
	if with == "" {
		return nil, "Not done: what is before them has nothing this can name. Ask the person what they mean."
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		out[k] = v
	}
	for _, k := range its {
		out[k] = with
	}
	return out, ""
}
