package port

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"gopkg.in/yaml.v3"

	"github.com/perotheia/theia/go/limits"
)

const (
	maxPrompt   = 2048             // bytes of prompt.md
	maxDeadline = 3 * time.Second  // of a call; a handler that needs longer answers "started" (her core's CarryWait)
	maxWithin   = time.Minute      // until a deed only sent must be settled
	maxAgain    = 30 * time.Second // that a read may be asked again and again (her voice gives a tool 45 s)
	maxAnswer   = 16 << 10         // of an answer, to her model
	reasonEnum  = "system_ivx_plugin.PluginReason"
	stampType   = "system_ivx_plugin.PluginStamp"
	reasonOK    = "PLUGIN_OK"
)

// Pack is what a plugin's folder nina/ says, checked as a whole: one fault and nothing of it is used.
type Pack struct {
	Model string // first 16 hex digits of the SHA-256 of messages.binpb: what a running node says today
	// Bound: the same of messages.binpb followed by bounds.options (`cat messages.binpb bounds.options | sha256sum`):
	// what a node is to say, so that one built with other sizes than the installed file does not attach (revisor,
	// s-9421bfa0 step 4, finding 10b). Until every plugin's build says it, Model is taken too, and her log says which.
	Bound  string
	State  Op
	Attend Op // of the car's screen: the operation that takes what she attends to (attention.go); else its Request is nil
	Tools  []*Tool
	Prompt string // prompt.md: what she must know of it beyond its tools' words

	Verbs  map[string]*Tool // by the verb of its rules: the tool's name in capitals
	Named  []string         // every verb of its rules (intent.yaml), a tool's or not
	Things *Things          // the things it has, nil: it is one thing (a radio)
	// Form: the form its tools.yaml says it is written in (0: it says none, the form before the line). Late: with no
	// form said, the keys of a later form that it uses all the same.
	Form int
	Late []string
	// About: the classes of hers its tools read, for a plugin that only reads (tools.yaml's about:). A plugin with rules
	// has none here: its port says what its tools are about (is_a, does, reads), and one place says a thing.
	About    []string
	Rules    bool // it brings rules (nina/rules). Without: every tool of it only reads, and nothing is loaded
	readings map[string]reading
	sounds   match // readings.yaml's sounds: the state in which it is heard (nil: it names none)
	// going: readings.yaml's going: for a class its rules begin and end (music), the state in which that goes on.
	// Her director is told at each change, whoever caused it (deed.go: took; revisor's finding 4).
	going  map[string]match
	byName map[string]*Tool
	// said: answers.yaml's whole: and always: (Words): the numbers of its answers that are said whole, and the
	// yes-or-noes that are said when they are no, by message and field
	said   saidHow
	limits map[string]limits.Field
	// logs, open, held: which of its fields' values may be written to a log, by the fields' names (held.go)
	logs       map[string]logField
	open, held map[string]bool
}

// Op is one operation of the plugin's interface: its request and its reply. (Descriptors have messages only, so
// the operation is named by its two messages.)
type Op struct {
	Request, Reply protoreflect.MessageDescriptor
}

// Tool is an operation as her voice has it.
type Tool struct {
	Name, Description string
	Op                Op
	Read              bool // it only answers: nobody is asked
	Deadline          time.Duration
	Sent              *Sent // the answer is not the end of it
	// Again: a read whose answer is not there yet (nil: its first answer is its answer).
	Again *Again
	// About: for a plugin that only reads, the class of hers this tool reads (tools.yaml's about:, on the tool or at
	// the top for all; "" none said). No permission and no deed: it lets nothing be done.
	About string
	// Asked: a read that she makes only on the person's question or request, never on a remark (Asked, AskedClasses).
	Asked bool
	// Thing: in a plugin with things (Pack.Things), the field of its request that says which thing the deed is
	// about (tools.yaml's thing:). Then its sent, its say and its reading speak of that element, not of the state.
	Thing  protoreflect.FieldDescriptor
	fields map[string]fieldSays
}

// Things: the things a plugin has (a cabin's zones): the elements of one repeated field of its state, each with a
// key, the plugin's own word for it (tools.yaml's top line things: {field, key}). Revisor's finding 5 and the ruling
// of 24 December (s-9421bfa0 steps/step5-zone.md, step5-zone-revisor.md): with one state and one open deed for a
// plugin, "warmer in the back" and then "cooler in front" ended the first as not known though it had happened.
type Things struct {
	Field protoreflect.FieldDescriptor // of the state: a repeated message
	Key   protoreflect.FieldDescriptor // of the element: a bounded string, or an enum
	// Kind: what each of them is, a type of the plugin's port.llp (`type air_zone < individual open.`), the same for
	// every element: what a thing is does not change with its state. Her link judges the word when the plugin is taken.
	// With Kinds it is only what one of them is when none is named (Frame), and may be empty: then there is no saying.
	Kind  string
	Kinds *Kinds // the things are of several kinds (nil: all of them are of Kind)
}

// Kinds: what each thing is, where a plugin's things are not all the same (things: {…, kinds: {by, of}}): a verb of its
// port over several types (`does(on, begin, X) :- X : room_thing.`) is then a deed on the class of the thing that was
// called, by her link (ontolink Offer.Kinds; nina-core PackageThing). By: the field of the element that says it, a
// bounded string or an enum: one of the plugin's own where it has one, else the key. Of: each value → its type. A thing
// whose value is not in the table has no kind: it is not declared, and no deed on it is done (Things.KindOf).
type Kinds struct {
	By protoreflect.FieldDescriptor
	Of map[string]string
}

// KindOf: what an element of the state is, by a type of the plugin's port; "": its package does not say, and nobody guesses.
func (y *Things) KindOf(el protoreflect.Message) string {
	if y.Kinds == nil {
		return y.Kind
	}
	return y.Kinds.Of[wordIn(el, y.Kinds.By)]
}

// Unnamed is her link's name ("device") for a thing of the plugin's that nobody named: no key is written so.
const Unnamed = "\x00unnamed"

// SayKinds says to her link what the plugin's things are before any is known: say(thing, kind) is core.PackageThing. Each
// type is one its port has, by her link's own check, and a thing that is not named is of the general kind, where there is one.
func (p *Pack) SayKinds(say func(thing, kind string) error) error {
	if p.Things == nil {
		return nil
	}
	if k := p.Things.Kind; k != "" {
		for _, thing := range []string{"", Unnamed} {
			if err := say(thing, k); err != nil {
				return fmt.Errorf("nina/tools.yaml: things: kind: %w", err)
			}
		}
	}
	if p.Things.Kinds != nil {
		for _, k := range slices.Compact(slices.Sorted(maps.Values(p.Things.Kinds.Of))) {
			if err := say("", k); err != nil {
				return fmt.Errorf("nina/tools.yaml: things: kinds: %w", err)
			}
		}
	}
	return nil
}

type fieldSays struct {
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
}

// Form: the version of the form of a plugin's nina/ folder that she reads up to (tools.yaml's `form:`, one whole
// number at its top; ivx-controller's ruling of 24 December on theia's proposal, with revisor's condition). A pack of
// a higher form is refused before anything of it is read: "made for a newer Nina". It does not make her lenient: a key
// she does not know is refused as before, and a key of a later form than the pack says is refused too. The number is
// raised when a key is added that changes what a deed means or how it ends, or what a node must say; the
// specification (8.11) keeps the list of what each number added.
//
//	1  the form before the line (a pack without `form:`)
//	2  form:, about:, things: {field, key, kind}, thing:, sent.unknown, sent.overtaken; the node's word of its
//	   model covers bounds.options
//	3  again: {while, within_ms}, on a tool that only reads
//
// things: {kinds} has no number: no pack of before is read otherwise for it, and a Nina of before refuses the key itself.
const Form = 3

// Sent: how the plugin's state settles a deed that was only sent. In OK it happened; in Unknown (nil: none) whether it
// happened cannot be seen (the car did not report it in time); in Overtaken (nil: none) somebody's own act came after
// it (a hand on the dial, a stop on the screen, another's request): a newer deed, a person's, and hers ends as not
// known with nothing said, as it does for her own newer deed; outside all four it did not.
// Say names the state's field for what went wrong: set, she says it aloud. For a deed about a thing the fields are
// the element's.
type Sent struct {
	While, OK, Unknown, Overtaken match
	Within                        time.Duration
	Say                           protoreflect.FieldDescriptor
}

// Again: the answers of a read that say "not there yet": enum fields of its reply (tools.yaml's again: {while,
// within_ms}). No handler of a plugin waits for the network, so a search or a route answers at once that it is out, and
// the same request a moment later has the answer. Asking again is this port's, never her model's: a model that forgets
// it, or tells the person half of it, is no answer. Within: how long at most, from the first call.
type Again struct {
	While  match
	Within time.Duration
}

// match: enum fields of the state and the values they may have, all of them.
type match map[protoreflect.FieldDescriptor][]protoreflect.EnumNumber

func (m match) of(s protoreflect.Message) bool {
	for f, vs := range m {
		if !slices.Contains(vs, s.Get(f).Enum()) {
			return false
		}
	}
	return true
}

// atStart: a field of the match is at its enum's 0, the plugin's start value (it knows of no deed).
func (m match) atStart(s protoreflect.Message) bool {
	for f := range m {
		if s.Get(f).Enum() == 0 {
			return true
		}
	}
	return false
}

// reading: which atoms of its rules a field of its state is, for one verb.
type reading struct {
	field protoreflect.FieldDescriptor
	atoms map[protoreflect.EnumNumber][]string
	other []string // "*"
}

type toolsFile struct {
	Form   int    `yaml:"form"`
	About  string `yaml:"about"`
	State  opFile `yaml:"state"`
	Things *struct {
		Field string `yaml:"field"`
		Key   string `yaml:"key"`
		Kind  string `yaml:"kind"`
		Kinds *struct {
			By string              `yaml:"by"`
			Of map[string][]string `yaml:"of"`
		} `yaml:"kinds"`
	} `yaml:"things"`
	Tools []struct {
		Name        string `yaml:"name"`
		opFile      `yaml:",inline"`
		Description string               `yaml:"description"`
		Fields      map[string]fieldSays `yaml:"fields"`
		Read        *bool                `yaml:"read"` // the model says it (reads, below): this may only agree
		DeadlineMS  int                  `yaml:"deadline_ms"`
		Thing       string               `yaml:"thing"`
		About       string               `yaml:"about"`
		Sent        *struct {
			While     map[string][]string `yaml:"while"`
			OK        map[string][]string `yaml:"ok"`
			Unknown   map[string][]string `yaml:"unknown"`
			Overtaken map[string][]string `yaml:"overtaken"`
			WithinMS  int                 `yaml:"within_ms"`
			Say       string              `yaml:"say"`
		} `yaml:"sent"`
		Again *struct {
			While    map[string][]string `yaml:"while"`
			WithinMS int                 `yaml:"within_ms"`
		} `yaml:"again"`
	} `yaml:"tools"`
}

type opFile struct {
	Request string `yaml:"request"`
	Reply   string `yaml:"reply"`
}

// hers are the words her core and her dialogue put into a call beside the plugin's fields.
var hers = []string{"intent", "force", "quote", "manner", "for_minutes", "act", "evidence", "device"}

// readsOf: which requests of the plugin's own operations only read, as its model says it. The plugin's build writes
// its interfaces as services into messages.binpb, an operation that ends in `// reads` in the model as an rpc with
// idempotency_level = NO_SIDE_EFFECTS (ivx-hmi plugins/operations.py). It is under the hash the running node says
// too. No mark is a deed: what forgets it is asked too much, and never done unasked. mixed: a request of two
// operations that differ. Only the plugin's own package: what it imports has no operations of its own for her.
func readsOf(set *descriptorpb.FileDescriptorSet, own string) (reads, mixed map[protoreflect.FullName]bool, services int) {
	reads, mixed = map[protoreflect.FullName]bool{}, map[protoreflect.FullName]bool{}
	for _, f := range set.File {
		if f.GetPackage() != own {
			continue
		}
		for _, sv := range f.Service {
			services++
			for _, m := range sv.Method {
				q := protoreflect.FullName(strings.TrimPrefix(m.GetInputType(), "."))
				only := m.GetOptions().GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS
				if was, there := reads[q]; there && was != only {
					mixed[q] = true
				}
				reads[q] = only
			}
		}
	}
	return reads, mixed, services
}

func readsOrActs(only bool) string {
	if only {
		return "only reads"
	}
	return "is a deed"
}

// ReadPack reads dir (a plugin's nina/) and checks it: every fault is in the error.
// NewerForm: a pack written in a later form than she reads. The one refusal of a pack a person can act on (a newer
// Nina), so her answer to its Attach says it in these words; every other fault of a pack is for whoever made it.
type NewerForm struct{ Has, Reads int }

func (e NewerForm) Error() string {
	return fmt.Sprintf("made for a newer Nina (form %d, she reads up to %d)", e.Has, e.Reads)
}

func ReadPack(dir string) (*Pack, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "messages.binpb"))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	p := &Pack{Model: hex.EncodeToString(sum[:])[:16], Verbs: map[string]*Tool{}, byName: map[string]*Tool{}, readings: map[string]reading{}}
	if b, err := os.ReadFile(filepath.Join(dir, "bounds.options")); err == nil { // read again below, where a fault of it is said
		sum := sha256.Sum256(append(slices.Clone(raw), b...))
		p.Bound = hex.EncodeToString(sum[:])[:16]
	}
	set := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(raw, set); err != nil {
		return nil, fmt.Errorf("messages.binpb: %w", err)
	}
	files, err := protodesc.NewFiles(set) // of this plugin alone: two plugins may have messages of one name
	if err != nil || len(set.File) == 0 {
		return nil, fmt.Errorf("messages.binpb: %d files, %v", len(set.File), err)
	}
	own := set.File[len(set.File)-1].GetPackage() // protoc puts what is imported first
	reads, mixed, services := readsOf(set, own)
	p.Attend = attendOf(set, func(n protoreflect.FullName) protoreflect.MessageDescriptor {
		d, _ := files.FindDescriptorByName(n)
		m, _ := d.(protoreflect.MessageDescriptor)
		return m
	})
	if p.limits, err = readBounds(filepath.Join(dir, "bounds.options"), files); err != nil {
		return nil, err
	}
	// Which form it is written in, before anything else of it is read: a pack of a newer form has keys she does not
	// know, and her refusal says that, not what her yaml reader stumbled over.
	var form struct {
		Form *int `yaml:"form"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "tools.yaml")); err != nil {
		return nil, err
	} else if err := yaml.Unmarshal(b, &form); err == nil && form.Form != nil {
		switch p.Form = *form.Form; {
		case p.Form > Form:
			return nil, NewerForm{Has: p.Form, Reads: Form}
		case p.Form < 1:
			return nil, fmt.Errorf("tools.yaml: form: %d is no form (a whole number from 1)", p.Form)
		}
	}
	var t toolsFile
	if err := strict(filepath.Join(dir, "tools.yaml"), &t); err != nil {
		return nil, err
	}
	var why []error
	no := func(f string, a ...any) { why = append(why, fmt.Errorf(f, a...)) }
	// of: a key of form 2 in this pack. One that says form 1 is refused for it. One that says no form is taken
	// until the plugins' generator writes the line (ivx-hmi), and Late says what it used: then it is refused too.
	of := func(key, at string) {
		if at != "" {
			key = at + ": " + key
		}
		switch {
		case p.Form == 1:
			no("%s is of form 2, and the pack says form 1", key)
		case p.Form == 0 && !slices.Contains(p.Late, key):
			p.Late = append(p.Late, key)
		}
	}
	if t.About != "" {
		of("about", "")
	}
	if t.Things != nil {
		of("things", "")
	}
	switch b, err := os.ReadFile(filepath.Join(dir, "prompt.md")); {
	case err != nil:
		no("%v", err)
	case len(b) > maxPrompt:
		no("prompt.md has %d bytes, more than %d", len(b), maxPrompt)
	case !utf8.Valid(b) || strings.TrimSpace(string(b)) == "":
		no("prompt.md is empty or no text")
	default:
		p.Prompt = strings.TrimSpace(string(b))
	}
	op := func(at string, o opFile) (out Op) {
		find := func(n string) protoreflect.MessageDescriptor {
			if !strings.Contains(n, ".") {
				n = own + "." + n
			}
			d, _ := files.FindDescriptorByName(protoreflect.FullName(n))
			m, _ := d.(protoreflect.MessageDescriptor)
			if m == nil {
				no("%s: no message %q", at, n)
			}
			return m
		}
		return Op{find(o.Request), find(o.Reply)}
	}
	p.State = op("state", t.State)
	if y := t.Things; y != nil && p.State.Reply != nil {
		f := p.State.Reply.Fields().ByName(protoreflect.Name(y.Field))
		switch {
		case f == nil || !f.IsList() || f.Message() == nil:
			no("things: the state has no repeated message field %q", y.Field)
		default:
			k := f.Message().Fields().ByName(protoreflect.Name(y.Key))
			if k == nil || k.IsList() || k.Kind() != protoreflect.StringKind && k.Enum() == nil {
				no("things: %s has no field %q that is one string or one enum", f.Message().Name(), y.Key)
			} else if k.Kind() == protoreflect.StringKind && p.limits[string(k.FullName())].Size <= 0 {
				no("things: the key %s has no bound (max_size)", k.Name())
			} else if (y.Kinds == nil || y.Kind != "") && !className.MatchString(y.Kind) {
				no("things: kind: %q is no name of a type; say what each of them is by a type of the plugin's port.llp (things: {field: %s, key: %s, kind: TYPE})", y.Kind, y.Field, y.Key)
			} else {
				p.Things = &Things{Field: f, Key: k, Kind: y.Kind}
				if y.Kinds != nil {
					p.Things.Kinds = p.readKinds(k, y.Kinds.By, y.Kinds.Of, no)
				}
			}
		}
	}
	if services == 0 {
		no("messages.binpb has no services of %s: which operations only read is the model's to say (an operation that ends in `// reads`), "+
			"and this plugin was built before its build wrote that. Build it again", own)
	} else if q := p.State.Request; q != nil {
		if only, known := reads[q.FullName()]; !known || !only || mixed[q.FullName()] {
			no("state: %s is not the request of an operation that only reads, by the model", q.Name())
		}
	}
	// A plugin whose tools all only read brings no rules: no nina/rules at all (a deed then finds no verb, below). One
	// that has the folder has all of it.
	var verbs []string
	if st, err := os.Stat(filepath.Join(dir, "rules")); err == nil && st.IsDir() {
		p.Rules = true
		if verbs, err = readVerbs(filepath.Join(dir, "rules", "intent.yaml")); err != nil {
			no("%v", err)
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		no("%v", err)
	}
	p.Named = verbs
	matches := func(at string, on protoreflect.MessageDescriptor, in map[string][]string) match {
		m := match{}
		for f, vs := range in {
			d := enumField(on, f)
			if d == nil {
				no("%s: %s has no enum field %q", at, whose(on, p), f)
				continue
			}
			for _, v := range vs {
				if e := enumValue(d.Enum(), v); e != nil {
					m[d] = append(m[d], e.Number())
				} else {
					no("%s: %s has no value %q", at, f, v)
				}
			}
			if len(m[d]) == 0 {
				no("%s: %s with no value", at, f)
			}
		}
		if len(m) == 0 {
			no("%s: it names no field", at)
		}
		return m
	}
	if t.About != "" && p.Rules {
		no("about: %s, and the plugin has nina/rules: its port says what its tools are about, and one place says a thing", t.About)
	}
	for _, y := range t.Tools {
		x := &Tool{Name: y.Name, Description: strings.TrimSpace(y.Description), fields: y.Fields,
			Deadline: time.Duration(y.DeadlineMS) * time.Millisecond, Op: op(y.Name, y.opFile)}
		if x.Name == "" || ident.MatchString(x.Name) || p.byName[x.Name] != nil {
			no("a tool's name %q is empty, no identifier, or there twice", x.Name)
		}
		if x.Description == "" {
			no("%s: no description", x.Name)
		}
		if x.Deadline <= 0 || x.Deadline > maxDeadline {
			no("%s: deadline_ms from 1 to %d", x.Name, maxDeadline.Milliseconds())
		}
		if x.Op.Request == nil || x.Op.Reply == nil || p.State.Reply == nil || services == 0 {
			continue
		}
		// Whether it only reads is the model's word alone (revisor, s-9421bfa0 step 4, finding 1; ivx-controller's
		// ruling): a read is called with nobody asked, so a word in a file an author writes must not make one.
		only, known := reads[x.Op.Request.FullName()]
		switch q := x.Op.Request; {
		case !known:
			no("%s: %s is the request of no operation in the model's services, so the model does not say whether it only reads", x.Name, q.Name())
			continue
		case mixed[q.FullName()]:
			no("%s: %s is the request of an operation that only reads and of one that does not: one request for each operation", x.Name, q.Name())
			continue
		case y.Read != nil && *y.Read != only:
			no("%s: tools.yaml says `read: %v`, and by the model its operation %s: the model decides "+
				"(an operation that only reads ends in `// reads` there). Take the word out of tools.yaml", x.Name, *y.Read, readsOrActs(only))
			continue
		}
		x.Read = only
		// What class of hers it reads: said in this file only by a plugin that brings no rules (revisor's line, ruled
		// on s-249cf2bd: at the top for all its tools, and on a tool that reads another class).
		if y.About != "" {
			of("about", x.Name)
		}
		if y.Thing != "" {
			of("thing", x.Name)
		}
		if x.About = y.About; x.About == "" {
			x.About = t.About
		}
		switch {
		case y.About != "" && p.Rules:
			no("%s: about: %s, and the plugin has nina/rules: its port says what its tools are about, and one place says a thing", x.Name, y.About)
		case p.Rules: // the line at the top: said once, below
			x.About = ""
		case x.About != "" && !className.MatchString(x.About):
			no("%s: about: %q is no name of a class", x.Name, x.About)
		case x.About != "" && !slices.Contains(p.About, x.About):
			p.About = append(p.About, x.About)
		}
		x.Asked = x.Read && AskedClasses[x.About]
		// Which thing it is about: a deed of a plugin with things says it, by a field of its request of the key's
		// type and bound. An absent word never means all of them (revisor, c): a forgotten thing: would be a deed
		// on every zone.
		switch {
		case y.Thing != "" && p.Things == nil:
			no("%s: thing: %s, and the plugin has no things (the top line `things: {field: …, key: …}`)", x.Name, y.Thing)
		case y.Thing != "" && x.Read:
			no("%s: it only reads: thing: is for a deed", x.Name)
		case y.Thing != "":
			if f := x.Op.Request.Fields().ByName(protoreflect.Name(y.Thing)); f == nil || f.IsList() {
				no("%s: thing: its request has no field %q", x.Name, y.Thing)
			} else if k := p.Things.Key; f.Kind() != k.Kind() || f.Enum() != nil && f.Enum().FullName() != k.Enum().FullName() ||
				f.Kind() == protoreflect.StringKind && p.limits[string(f.FullName())].Size != p.limits[string(k.FullName())].Size {
				no("%s: thing: its request's %s is not of the type and bound of the things' key %s", x.Name, f.Name(), k.Name())
			} else {
				x.Thing = f
			}
		case p.Things != nil && !x.Read:
			no("%s: the plugin has things, and this deed does not say which of them it is about (thing: a field of its request). "+
				"An absent word never means all of them", x.Name)
		}
		on := p.State.Reply // what its sent and its say speak of
		if x.Thing != nil {
			on = p.Things.Field.Message()
		}
		for f := range y.Fields {
			if x.Op.Request.Fields().ByName(protoreflect.Name(f)) == nil {
				no("%s: its request has no field %q", x.Name, f)
			}
		}
		for i := range x.Op.Request.Fields().Len() {
			f := x.Op.Request.Fields().Get(i)
			if slices.Contains(hers, string(f.Name())) {
				no("%s: the field name %q is hers", x.Name, f.Name())
			}
			if f.IsList() || f.IsMap() || f.Message() != nil || f.Kind() == protoreflect.BytesKind {
				no("%s: its request's field %s is not one plain value", x.Name, f.Name())
			}
		}
		if !x.Read {
			verb := strings.ToUpper(x.Name)
			if !slices.Contains(verbs, verb) {
				no("%s: by the model it is a deed, and its rules have no verb %s: a deed is never done unjudged", x.Name, verb)
			}
			if d := x.Op.Reply.Fields().ByName("reason"); d == nil || d.Enum() == nil || d.Enum().FullName() != reasonEnum {
				no("%s: a deed's reply needs a field `reason` of %s", x.Name, reasonEnum)
			}
			p.Verbs[verb] = x
		}
		if s := y.Sent; s != nil {
			x.Sent = &Sent{While: matches(x.Name+": sent.while", on, s.While), OK: matches(x.Name+": sent.ok", on, s.OK),
				Within: time.Duration(s.WithinMS) * time.Millisecond}
			if s.Unknown != nil {
				x.Sent.Unknown = matches(x.Name+": sent.unknown", on, s.Unknown)
				of("sent.unknown", x.Name)
			}
			if s.Overtaken != nil {
				x.Sent.Overtaken = matches(x.Name+": sent.overtaken", on, s.Overtaken)
				of("sent.overtaken", x.Name)
			}
			if x.Read {
				no("%s: it only reads, so nothing of it is sent", x.Name)
			}
			if x.Sent.Within <= 0 || x.Sent.Within > maxWithin {
				no("%s: sent.within_ms from 1 to %d", x.Name, maxWithin.Milliseconds())
			}
			if s.Say != "" {
				if x.Sent.Say = enumField(on, s.Say); x.Sent.Say == nil {
					no("%s: sent.say: %s has no enum field %q", x.Name, whose(on, p), s.Say)
				}
			}
		}
		if g := y.Again; g != nil {
			if p.Form < 3 { // no pack without a form had it: nothing to be lenient about
				no("%s: again is of form 3, and the pack says form %d", x.Name, p.Form)
			}
			if !x.Read {
				no("%s: again: is for a tool that only reads: a deed is never made twice", x.Name)
			}
			x.Again = &Again{While: matches(x.Name+": again.while", x.Op.Reply, g.While), Within: time.Duration(g.WithinMS) * time.Millisecond}
			if x.Again.Within <= x.Deadline || x.Again.Within > maxAgain {
				no("%s: again.within_ms more than its deadline_ms, to %d", x.Name, maxAgain.Milliseconds())
			}
		}
		p.Tools, p.byName[x.Name] = append(p.Tools, x), x
	}
	if p.State.Reply != nil {
		if stampField(p.State.Reply) == nil {
			no("state: %s has no field of %s", p.State.Reply.Name(), stampType)
		}
		why = append(why, p.readReadings(filepath.Join(dir, "readings.yaml"))...)
	}
	why = append(why, p.readAnswers(filepath.Join(dir, "answers.yaml"), files, own)...)
	why = append(why, p.readLog(filepath.Join(dir, "log.yaml"))...)
	if len(why) > 0 {
		return nil, errors.Join(why...)
	}
	return p, nil
}

func strict(file string, into any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	return nil
}

func readVerbs(file string) (out []string, err error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var y struct {
		Verbs []struct {
			Verb string `yaml:"verb"`
		} `yaml:"verbs"`
	}
	err = yaml.Unmarshal(b, &y)
	for _, v := range y.Verbs {
		out = append(out, v.Verb)
	}
	return out, err
}

// readingsFile is readings.yaml: for a verb, which atoms of its rules a field of its state is; and, by its own key,
// in which state the plugin is heard.
type readingsFile struct {
	Sounds map[string][]string            `yaml:"sounds"` // field: values, all of them, as tools.yaml's sent.ok
	Going  map[string]map[string][]string `yaml:"going"`  // a class of its rules: field: values
	Verbs  map[string]struct {
		Field string              `yaml:"field"`
		Atoms map[string][]string `yaml:"atoms"`
	} `yaml:",inline"`
}

// readSets reads which sets of atoms its rules take for each verb (rules/host.yaml, readings: verbs:).
func readSets(file string) (map[string][][]string, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // rules whose host is told nothing and reads nothing
	}
	if err != nil {
		return nil, err
	}
	var y struct {
		Readings struct {
			Verbs map[string][][]string `yaml:"verbs"`
		} `yaml:"readings"`
	}
	if err := yaml.Unmarshal(b, &y); err != nil {
		return nil, fmt.Errorf("rules/host.yaml: %w", err)
	}
	return y.Readings.Verbs, nil
}

// oneOf: atoms are one of the sets, in any order.
func oneOf(atoms []string, sets [][]string) bool {
	for _, set := range sets {
		if len(set) == len(atoms) && !slices.ContainsFunc(atoms, func(a string) bool { return !slices.Contains(set, a) }) {
			return true
		}
	}
	return false
}

func (p *Pack) readReadings(file string) (why []error) {
	var y readingsFile
	err := strict(file, &y)
	if errors.Is(err, os.ErrNotExist) && !p.Rules { // no rules: nothing of its state is read for them
		return nil
	}
	if err != nil && !errors.Is(err, io.EOF) { // an empty file: its rules read nothing
		return []error{err}
	}
	// What its rules take for a verb is rules/host.yaml's: an atom they have no set for is a deed that her link
	// refuses every time, with words that say nothing of it (revisor, s-9421bfa0 step 4, finding 7).
	sets, err := readSets(filepath.Join(filepath.Dir(file), "rules", "host.yaml"))
	if err != nil {
		why = append(why, err)
	}
	for verb, r := range y.Verbs {
		on := p.State.Reply // a deed about a thing reads that thing
		if t := p.Verbs[verb]; t != nil && t.Thing != nil {
			on = p.Things.Field.Message()
		}
		d := enumField(on, r.Field)
		if p.Verbs[verb] == nil || d == nil {
			why = append(why, fmt.Errorf("readings.yaml: %s: no such deed, or %s has no enum field %q", verb, whose(on, p), r.Field))
			continue
		}
		x := reading{field: d, atoms: map[protoreflect.EnumNumber][]string{}, other: r.Atoms["*"]}
		for v, atoms := range r.Atoms {
			if e := enumValue(d.Enum(), v); e != nil {
				x.atoms[e.Number()] = atoms
			} else if v != "*" {
				why = append(why, fmt.Errorf("readings.yaml: %s: %s has no value %q", verb, r.Field, v))
			}
			if !oneOf(atoms, sets[verb]) {
				why = append(why, fmt.Errorf("readings.yaml: %s: %s %s gives its rules %v, which is none of the sets rules/host.yaml has for %s: %v",
					verb, r.Field, v, atoms, verb, sets[verb]))
			}
		}
		p.readings[verb] = x
	}
	for verb := range sets {
		if _, ok := y.Verbs[verb]; !ok && len(sets[verb]) > 0 {
			why = append(why, fmt.Errorf("readings.yaml: its rules read %v for %s (rules/host.yaml), and it gives them nothing: the deed would be refused every time",
				sets[verb], verb))
		}
	}
	states := func(at string, in map[string][]string) match {
		m := match{}
		for f, vs := range in {
			d := enumField(p.State.Reply, f)
			if d == nil {
				why = append(why, fmt.Errorf("readings.yaml: %s: the state has no enum field %q", at, f))
				continue
			}
			for _, v := range vs {
				if e := enumValue(d.Enum(), v); e != nil {
					m[d] = append(m[d], e.Number())
				} else {
					why = append(why, fmt.Errorf("readings.yaml: %s: %s has no value %q", at, f, v))
				}
			}
			if len(vs) == 0 {
				why = append(why, fmt.Errorf("readings.yaml: %s: %s with no value", at, f))
			}
		}
		if len(in) == 0 {
			why = append(why, fmt.Errorf("readings.yaml: %s: it names no field (leave the key out where there is nothing to say)", at))
		}
		return m
	}
	if y.Sounds != nil {
		p.sounds = states("sounds", y.Sounds)
	}
	for class, in := range y.Going {
		if !p.Rules {
			why = append(why, fmt.Errorf("readings.yaml: going: %s: it has no rules, so nothing of it begins or ends for her", class))
			continue
		}
		if p.going == nil {
			p.going = map[string]match{}
		}
		p.going[class] = states("going: "+class, in)
	}
	return why
}

// Going: for each class readings.yaml's going names, whether the state says that it goes on.
func (p *Pack) Going(state protoreflect.Message) map[string]bool {
	out := map[string]bool{}
	for class, m := range p.going {
		out[class] = m.of(state)
	}
	return out
}

// Keeps: the classes readings.yaml's going names, sorted.
func (p *Pack) Keeps() []string { return slices.Sorted(maps.Keys(p.going)) }

// readBounds reads nanopb's sizes, by which a node's C++ structs are made: a longer value cannot be decoded there.
func readBounds(file string, files interface {
	FindDescriptorByName(protoreflect.FullName) (protoreflect.Descriptor, error)
}) (map[string]limits.Field, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	out := map[string]limits.Field{}
	for _, l := range strings.Split(string(b), "\n") {
		w := strings.Fields(l)
		if len(w) < 2 || strings.HasPrefix(w[0], "#") {
			continue
		}
		d, err := files.FindDescriptorByName(protoreflect.FullName(w[0]))
		f, ok := d.(protoreflect.FieldDescriptor)
		if err != nil || !ok {
			return nil, fmt.Errorf("bounds.options: no field %s", w[0])
		}
		lim := out[w[0]]
		for _, o := range w[1:] {
			k, v, _ := strings.Cut(o, ":")
			if k != "max_size" && k != "max_count" {
				continue
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("bounds.options: %s: %q", w[0], o)
			}
			switch {
			case k == "max_count":
				lim.Count = orEmpty(n)
			case f.Kind() == protoreflect.StringKind:
				lim.Size = orEmpty(n - 1) // C's closing zero
			default:
				lim.Size = orEmpty(n)
			}
		}
		out[w[0]] = lim
	}
	return out, nil
}

// orEmpty: in limits.Field 0 means no limit, and negative that it must be empty.
func orEmpty(n int) int {
	if n <= 0 {
		return -1
	}
	return n
}

func enumField(m protoreflect.MessageDescriptor, name string) protoreflect.FieldDescriptor {
	if d := m.Fields().ByName(protoreflect.Name(name)); d != nil && d.Enum() != nil && !d.IsList() {
		return d
	}
	return nil
}

func stampField(m protoreflect.MessageDescriptor) protoreflect.FieldDescriptor {
	for i := range m.Fields().Len() {
		if f := m.Fields().Get(i); f.Message() != nil && f.Message().FullName() == stampType {
			return f
		}
	}
	return nil
}

// valueName is an enum value as the author of the .art wrote it: Artheia puts the enum's name in front.
func valueName(e protoreflect.EnumDescriptor, v protoreflect.EnumValueDescriptor) string {
	return strings.TrimPrefix(string(v.Name()), string(e.Name())+"_")
}

func enumName(e protoreflect.EnumDescriptor, n protoreflect.EnumNumber) string {
	if v := e.Values().ByNumber(n); v != nil {
		return valueName(e, v)
	}
	return strconv.Itoa(int(n)) // a newer node's
}

// enumValue finds a value by its name in the .proto, <Enum>_<VALUE>, which a plugin's files use (ivx-controller,
// s-9421bfa0 step 4), or as the .art has it, which is what her model is shown.
func enumValue(e protoreflect.EnumDescriptor, name string) protoreflect.EnumValueDescriptor {
	for i := range e.Values().Len() {
		if v := e.Values().Get(i); valueName(e, v) == name || string(v.Name()) == name {
			return v
		}
	}
	return nil
}

// Schema is the tool's parameters for her model, from its request and its bounds.
func (p *Pack) Schema(t *Tool) map[string]any {
	props, required := map[string]any{}, []string{}
	for i := range t.Op.Request.Fields().Len() {
		f := t.Op.Request.Fields().Get(i)
		s := map[string]any{}
		switch f.Kind() {
		case protoreflect.StringKind:
			s["type"] = "string"
			if n := p.limits[string(f.FullName())].Size; n > 0 {
				s["maxLength"] = n
			}
		case protoreflect.BoolKind:
			s["type"] = "boolean"
		case protoreflect.FloatKind, protoreflect.DoubleKind:
			s["type"] = "number"
		case protoreflect.EnumKind:
			var vs []string
			for j := range f.Enum().Values().Len() {
				if v := f.Enum().Values().Get(j); v.Number() != 0 { // 0 is "not said"
					vs = append(vs, valueName(f.Enum(), v))
				}
			}
			s["type"], s["enum"] = "string", vs
		default:
			s["type"] = "integer"
		}
		name := string(f.Name())
		if d := t.fields[name].Description; d != "" {
			s["description"] = d
		}
		if t.fields[name].Required {
			required = append(required, name)
		}
		props[name] = s
	}
	sort.Strings(required)
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// Request makes the tool's typed request of a call's arguments, or says what does not fit, in words for her model.
// Values may come as text: her rules' frame has them so.
func (p *Pack) Request(t *Tool, args map[string]any) (proto.Message, error) {
	in := map[string]any{}
	for k, v := range args {
		if slices.Contains(hers, k) || v == nil {
			continue
		}
		f := t.Op.Request.Fields().ByName(protoreflect.Name(k))
		if f == nil {
			return nil, fmt.Errorf("%s takes no %q", t.Name, k)
		}
		s, text := v.(string)
		switch {
		case text && f.Kind() == protoreflect.BoolKind:
			b, err := strconv.ParseBool(s)
			if err != nil {
				return nil, fmt.Errorf("%s: %s is true or false, not %q", t.Name, k, s)
			}
			v = b
		case text && f.Enum() != nil:
			e := enumValue(f.Enum(), s)
			if e == nil {
				return nil, fmt.Errorf("%s: %s cannot be %q", t.Name, k, s)
			}
			v = string(e.Name())
		}
		in[k] = v
	}
	for k, f := range t.fields {
		if s, isText := in[k].(string); f.Required && (in[k] == nil || isText && strings.TrimSpace(s) == "") {
			return nil, fmt.Errorf("%s needs %q", t.Name, k)
		}
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	m := dynamicpb.NewMessage(t.Op.Request)
	if err := protojson.Unmarshal(b, m); err != nil {
		return nil, fmt.Errorf("%s: %v", t.Name, err)
	}
	return m, p.fits(m)
}

// fits checks the bounds here too, so that a value too long goes back to her model before anybody is asked.
func (p *Pack) fits(m protoreflect.Message) (err error) {
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if n := p.limits[string(f.FullName())].Size; f.Kind() == protoreflect.StringKind && n != 0 && len(v.String()) > max(n, 0) {
			err = fmt.Errorf("%s is longer than %d bytes", f.Name(), max(n, 0))
		}
		return err == nil
	})
	return err
}

// Atoms are the readings of its rules for a verb, from its state; none when the verb reads nothing.
// Atoms: what its rules read for a verb, of part: the state, or for a deed about a thing that thing (Part). No such
// thing: nothing, and its rules let nothing through that needs a reading.
func (p *Pack) Atoms(verb string, part protoreflect.Message) []string {
	r, ok := p.readings[verb]
	if !ok || part == nil {
		return nil
	}
	state := part
	if a, ok := r.atoms[state.Get(r.field).Enum()]; ok {
		return a
	}
	return r.other
}

// whose: the message a file's line speaks of, in words: the state, or a thing's element.
func whose(on protoreflect.MessageDescriptor, p *Pack) string {
	if p.State.Reply != nil && on == p.State.Reply {
		return "the state"
	}
	return "a thing (" + string(on.Name()) + ")"
}

// ThingOf: which thing a call of t is about, as the plugin's state would say its key ("" none said, or t is about
// no thing). args: her voice's, or her director's frame: the request's field by its name.
func (p *Pack) ThingOf(t *Tool, args map[string]any) string {
	if t == nil || t.Thing == nil {
		return ""
	}
	v, _ := args[string(t.Thing.Name())].(string)
	if e := t.Thing.Enum(); e != nil {
		if x := enumValue(e, v); x != nil {
			return valueName(e, x)
		}
		return ""
	}
	return v
}

func (p *Pack) keyOf(el protoreflect.Message) string { return wordIn(el, p.Things.Key) }

// wordIn: the value of a field of an element that is one string or one enum, as the plugin's files write it.
func wordIn(el protoreflect.Message, f protoreflect.FieldDescriptor) string {
	if e := f.Enum(); e != nil {
		return enumName(e, el.Get(f).Enum())
	}
	return el.Get(f).String()
}

// readKinds reads things: kinds: (Kinds). key: the things' key, which says what one is where no other field does.
func (p *Pack) readKinds(key protoreflect.FieldDescriptor, by string, of map[string][]string, no func(string, ...any)) *Kinds {
	f := key
	if by != "" {
		f = key.ContainingMessage().Fields().ByName(protoreflect.Name(by))
	}
	if f == nil || f.IsList() || f.Kind() != protoreflect.StringKind && f.Enum() == nil {
		no("things: kinds: by: %s has no field %q that is one string or one enum", key.ContainingMessage().Name(), by)
		return nil
	}
	size := p.limits[string(f.FullName())].Size
	if f.Enum() == nil && size <= 0 {
		no("things: kinds: by: %s has no bound (max_size)", f.Name())
	}
	if len(of) == 0 {
		no("things: kinds: of: says nothing; name each type of the plugin's port.llp with the values of %s that are of it (of: {TYPE: [VALUE]})", f.Name())
	}
	k := &Kinds{By: f, Of: map[string]string{}}
	for _, kind := range slices.Sorted(maps.Keys(of)) {
		if !className.MatchString(kind) {
			no("things: kinds: of: %q is no name of a type", kind)
		}
		if len(of[kind]) == 0 {
			no("things: kinds: of: %s: no value of %s is of it", kind, f.Name())
		}
		for _, v := range of[kind] {
			if e := f.Enum(); e != nil {
				x := enumValue(e, v)
				if x == nil {
					no("things: kinds: of: %s: %s has no value %q", kind, f.Name(), v)
					continue
				}
				v = valueName(e, x)
			} else if v == "" || size > 0 && len(v) > int(size) {
				no("things: kinds: of: %s: %q is no value %s can have (1 to %d bytes)", kind, v, f.Name(), size)
				continue
			}
			if was, twice := k.Of[v]; twice {
				no("things: kinds: of: %q is a %s and a %s: a thing is of one kind", v, was, kind)
			}
			k.Of[v] = kind
		}
	}
	return k
}

// Frame: a call's arguments as her link is asked about them (core.PackageDeed), with the thing they name in its own word
// for it ("device"), so that the class of that thing decides; one that names none is of the general kind (SayKinds).
func (p *Pack) Frame(t *Tool, args map[string]any) map[string]any {
	if t == nil || t.Thing == nil {
		return args
	}
	out := maps.Clone(args)
	if out == nil {
		out = map[string]any{}
	}
	if out["device"] = p.ThingOf(t, args); out["device"] == "" {
		out["device"] = Unnamed
	}
	return out
}

// Element: the thing of that key in the state, nil when the state has none.
func (p *Pack) Element(state protoreflect.Message, key string) protoreflect.Message {
	if p.Things == nil || state == nil || key == "" {
		return nil
	}
	l := state.Get(p.Things.Field).List()
	for i := range l.Len() {
		if el := l.Get(i).Message(); p.keyOf(el) == key {
			return el
		}
	}
	return nil
}

// ThingKeys: the things the state has, by their keys, in its order.
func (p *Pack) ThingKeys(state protoreflect.Message) (out []string) {
	if p.Things == nil || state == nil {
		return nil
	}
	l := state.Get(p.Things.Field).List()
	for i := range l.Len() {
		out = append(out, p.keyOf(l.Get(i).Message()))
	}
	return out
}

// Part: what a deed's sent, say and reading speak of: the state, or for a deed about a thing that thing's element
// (nil: the state has no such thing).
func (p *Pack) Part(t *Tool, state protoreflect.Message, thing string) protoreflect.Message {
	if t == nil || t.Thing == nil {
		return state
	}
	return p.Element(state, thing)
}

// Sounds: the plugin's state is one in which it is heard: readings.yaml's sounds says in which. Without that key it is
// never heard. (An atom of its rules named "sounding" says nothing here: that was a name with a second job.)
func (p *Pack) Sounds(state protoreflect.Message) bool {
	return p.sounds != nil && p.sounds.of(state)
}

// fields: fields of messages, by their message and name.
type fields map[protoreflect.FullName]map[protoreflect.Name]bool

// saidHow: what a pack's answers.yaml says of how its answers are said.
type saidHow struct{ whole, always fields }

// answers.yaml (optional, beside tools.yaml): what her port does with the fields of this plugin's answers before
// her model reads them. Two keys, each a message of the plugin's model and fields of it:
//
//	whole:                    # numbers said whole: rounded, a half up
//	  WeatherDay: [low, high] # each a float or a double (or a list of them)
//	always:                   # a yes-or-no that is said when it is no, too
//	  WeatherState: [invented] # each a bool
//
// always: a bool that is false is not on the wire and was left out of what she reads, so a rule of the plugin's
// prompt that turns on it ("invented": true) asked her model to notice that a key is MISSING from a long answer, and
// it called a real forecast invented in 2 of 10 (claudia's count, 25 December 2026). A field named here is there
// each time, true or false, and the prompt's rule reads what is there. Not every bool of every plugin: that would
// change what her model reads of all of them at once; the plugin names the ones a rule turns on.
//
// Why: a model handed "high": 5.6 and told to answer in whole degrees makes a whole number its own way, and she said
// "a high of five" beside a card that showed 6 (ivx-image, 25 December 2026); a card rounds a half up (JavaScript's
// Math.round), and so does her port: floor(x + 0.5), so that -0.5 is 0 as on the card. One rounder for her and the
// card; the card and its graph keep their tenths. A file of its own and no key of tools.yaml: a Nina that does not
// know it does not open it and says the tenths as before (ivx-controller's ruling of 25 December: "an older core
// ignores it"), and the pack's form is not raised: it changes neither what a deed means nor what a node says. Read
// strictly: a message or a field the model has not, or one that is no float, and the pack is refused in words.
type answersFile struct {
	Whole  map[string][]string `yaml:"whole"`
	Always map[string][]string `yaml:"always"`
}

func (p *Pack) readAnswers(file string, files interface {
	FindDescriptorByName(protoreflect.FullName) (protoreflect.Descriptor, error)
}, own string) (why []error) {
	var y answersFile
	err := strict(file, &y)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, io.EOF) { // none, or empty: nothing is said whole
		return nil
	}
	if err != nil {
		return []error{err}
	}
	read := func(key string, named map[string][]string, kind string, fits func(protoreflect.FieldDescriptor) bool) fields {
		var out fields
		for _, name := range slices.Sorted(maps.Keys(named)) {
			full := name
			if !strings.Contains(full, ".") {
				full = own + "." + full
			}
			d, _ := files.FindDescriptorByName(protoreflect.FullName(full))
			m, _ := d.(protoreflect.MessageDescriptor)
			if m == nil {
				why = append(why, fmt.Errorf("answers.yaml: %s: the model has no message %s", key, name))
				continue
			}
			for _, field := range named[name] {
				f := m.Fields().ByName(protoreflect.Name(field))
				if f == nil || f.IsMap() || !fits(f) {
					why = append(why, fmt.Errorf("answers.yaml: %s: %s has no %s field %q", key, name, kind, field))
					continue
				}
				if out == nil {
					out = fields{}
				}
				if out[m.FullName()] == nil {
					out[m.FullName()] = map[protoreflect.Name]bool{}
				}
				out[m.FullName()][f.Name()] = true
			}
		}
		return out
	}
	p.said.whole = read("whole", y.Whole, "float", func(f protoreflect.FieldDescriptor) bool {
		return f.Kind() == protoreflect.FloatKind || f.Kind() == protoreflect.DoubleKind
	})
	p.said.always = read("always", y.Always, "yes-or-no", func(f protoreflect.FieldDescriptor) bool {
		return f.Kind() == protoreflect.BoolKind && !f.IsList() && !f.HasPresence()
	})
	return why
}

// Words is a message of this plugin as her model reads it: JSON of what is set, enums by the author's names, without the stamp. A
// plain number is always there: 0 is a value (0 degrees, 0 mm of rain), and on the wire it is not "set". What is not
// known is a list with no element (Artheia has no optional), so a number left out would be read as not known.
//
// Of the stamp one thing is hers to read: how the plugin's own service or account does (PluginStamp.link), when that
// is news. It stands where the stamp stood, under "service", in words she can say (linkWords).
//
// The numbers its answers.yaml names are said whole, and the yes-or-noes it names are said when they are no. It is
// the pack's and no function of the package, so that nothing of a plugin reaches her model past its pack.
func (p *Pack) Words(m protoreflect.Message) string { return words(m, p.said) }

func words(m protoreflect.Message, w saidHow) string {
	b, err := json.Marshal(plain(m, w))
	if err != nil {
		return "{}"
	}
	if len(b) > maxAnswer {
		return fmt.Sprintf(`{"error":"the answer is too long to read (%d bytes)"}`, len(b))
	}
	return string(b)
}

func plain(m protoreflect.Message, w saidHow) map[string]any {
	out := map[string]any{}
	round, always := w.whole[m.Descriptor().FullName()], w.always[m.Descriptor().FullName()]
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if f.Message() != nil && f.Message().FullName() == stampType {
			if w := linkWords(v.Message()); w != "" {
				key := "service"
				if m.Descriptor().Fields().ByName("service") != nil { // a field of its own by that name keeps it
					key = "its_service"
				}
				out[key] = w
			}
			return true
		}
		one := func(v protoreflect.Value) any {
			switch {
			case f.Enum() != nil:
				return enumName(f.Enum(), v.Enum())
			case f.Message() != nil:
				return plain(v.Message(), w)
			case round[f.Name()]: // said whole: a half up, as a card rounds it
				return math.Floor(v.Float() + 0.5)
			}
			return v.Interface()
		}
		if f.IsMap() {
			return true // Artheia has none
		}
		if f.IsList() {
			var all []any
			for i := range v.List().Len() {
				all = append(all, one(v.List().Get(i)))
			}
			out[string(f.Name())] = all
			return true
		}
		out[string(f.Name())] = one(v)
		return true
	})
	for fs, i := m.Descriptor().Fields(), 0; i < fs.Len(); i++ {
		f := fs.Get(i)
		if _, said := out[string(f.Name())]; said || f.IsList() || f.IsMap() || f.HasPresence() || !number(f.Kind()) && !always[f.Name()] {
			continue
		}
		out[string(f.Name())] = m.Get(f).Interface()
	}
	return out
}

// linkWords: what a stamp's link says, for her: "" when it is no news (not said, or well). The five values are the
// shared model's (ivx manifests/ivx_plugin.art, PluginLink); each sentence says what is so and whether it is a fault,
// so that she does not call a service that is not set up broken, nor promise one that says no. UNSET is only what no
// switch of the person's can mend (ivx-controller, s-9421bfa0): what they switched off, or have not yet allowed, is
// the plugin's own state and no link; so its sentence names no yes of theirs, and no "never".
func linkWords(stamp protoreflect.Message) string {
	f := stamp.Descriptor().Fields().ByName("link")
	if f == nil || f.Enum() == nil {
		return "" // a plugin built before the stamp had it
	}
	v := f.Enum().Values().ByNumber(stamp.Get(f).Enum())
	if v == nil {
		return ""
	}
	name := string(v.Name())
	for suffix, words := range linkSentences {
		if strings.HasSuffix(name, suffix) {
			return words
		}
	}
	return "" // not said, well, or a value of a later model: no news she can put in words
}

func number(k protoreflect.Kind) bool {
	switch k {
	case protoreflect.BoolKind, protoreflect.EnumKind, protoreflect.StringKind, protoreflect.BytesKind,
		protoreflect.MessageKind, protoreflect.GroupKind:
		return false
	}
	return true
}

// Prefix checks that every tool and every verb of the plugin begins with one prefix and an underscore (the ledger's
// column for the plugin: web-radio's is radio), so that no two plugins can name a tool alike. want "": the prefix is
// the one its first tool has, and all others must have it too. It returns the prefix.
func (p *Pack) Prefix(want string) (string, error) {
	var names []string
	for _, t := range p.Tools {
		names = append(names, t.Name)
	}
	names = append(names, p.Named...)
	if want == "" {
		if len(names) == 0 {
			return "", nil
		}
		want, _, _ = strings.Cut(strings.ToLower(names[0]), "_")
	}
	if !prefix.MatchString(want) {
		return "", fmt.Errorf("the prefix %q: lower-case letters and digits, a letter first, no underscore", want)
	}
	var why []error
	for _, n := range names {
		if rest, ok := strings.CutPrefix(strings.ToLower(n), want+"_"); !ok || rest == "" {
			why = append(why, fmt.Errorf("%s does not begin with the plugin's prefix, %s_", n, want))
		}
	}
	return want, errors.Join(why...)
}

var prefix = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

var className = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// AskedClasses: the classes of hers whose read answers anything, so that a remark would become a search woven into her
// reply (Nina Live's user, 2026-12-19: "anything what I say, she do the search and mix the result from the search into
// conversation"). statement: what is said of the world, each with its source (the web's). A read of one is judged by her
// dialogue gate as a call of the person's turn (act, evidence), and made only on a question or a request; it is still no
// deed (it takes no quote). Nina Live's own rule (tasks.Tool.Asked), here by the class, not by the plugin's name.
var AskedClasses = map[string]bool{"statement": true}

// linkSentences: linkWords' five values that are news, by the end of the value's name.
var linkSentences = map[string]string{
	"_LINK_UNSET":       "not set up: something it needs is missing in this car (an address, an account). This is no fault; say that it is not set up.",
	"_LINK_UNSIGNED":    "signed out: its sign-in has lapsed. The person signs in again on its card; nothing is broken.",
	"_LINK_UNREACHABLE": "no answer: its service does not answer at the moment. It may come back; do not promise it.",
	"_LINK_REFUSED":     "refused: its service says no (not allowed, or asked too often). Trying again now does not help.",
}

// linkSays: the same sentences: a log may have them.
var linkSays = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range linkSentences {
		out[w] = true
	}
	return out
}()
