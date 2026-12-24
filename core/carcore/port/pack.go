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
	maxPrompt   = 2048            // bytes of prompt.md
	maxDeadline = 3 * time.Second // of a call; a handler that needs longer answers "started" (her core's CarryWait)
	maxWithin   = time.Minute     // until a deed only sent must be settled
	maxAnswer   = 16 << 10        // of an answer, to her model
	reasonEnum  = "system_ivx_plugin.PluginReason"
	stampType   = "system_ivx_plugin.PluginStamp"
	reasonOK    = "PLUGIN_OK"
)

// Pack is what a plugin's folder nina/ says, checked as a whole: one fault and nothing of it is used.
type Pack struct {
	Model  string // first 16 hex digits of the SHA-256 of messages.binpb: what the running node must say too
	State  Op
	Tools  []*Tool
	Prompt string // prompt.md: what she must know of it beyond its tools' words

	Verbs    map[string]*Tool // by the verb of its rules: the tool's name in capitals
	Named    []string         // every verb of its rules (intent.yaml), a tool's or not
	Rules    bool             // it brings rules (nina/rules). Without: every tool of it only reads, and nothing is loaded
	readings map[string]reading
	sounds   match // readings.yaml's sounds: the state in which it is heard (nil: it names none)
	// going: readings.yaml's going: for a class its rules begin and end (music), the state in which that goes on.
	// Her director is told at each change, whoever caused it (deed.go: took; revisor's finding 4).
	going  map[string]match
	byName map[string]*Tool
	limits map[string]limits.Field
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
	fields            map[string]fieldSays
}

type fieldSays struct {
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
}

// Sent: how the plugin's state settles a deed that was only sent. In OK it happened; outside While (and not OK) it
// did not. Say names the state's field for what went wrong: set, she says it aloud.
type Sent struct {
	While, OK match
	Within    time.Duration
	Say       protoreflect.FieldDescriptor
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

// reading: which atoms of its rules a field of its state is, for one verb.
type reading struct {
	field protoreflect.FieldDescriptor
	atoms map[protoreflect.EnumNumber][]string
	other []string // "*"
}

type toolsFile struct {
	State opFile `yaml:"state"`
	Tools []struct {
		Name        string `yaml:"name"`
		opFile      `yaml:",inline"`
		Description string               `yaml:"description"`
		Fields      map[string]fieldSays `yaml:"fields"`
		Read        *bool                `yaml:"read"` // the model says it (reads, below): this may only agree
		DeadlineMS  int                  `yaml:"deadline_ms"`
		Sent        *struct {
			While    map[string][]string `yaml:"while"`
			OK       map[string][]string `yaml:"ok"`
			WithinMS int                 `yaml:"within_ms"`
			Say      string              `yaml:"say"`
		} `yaml:"sent"`
	} `yaml:"tools"`
}

type opFile struct {
	Request string `yaml:"request"`
	Reply   string `yaml:"reply"`
}

// hers are the words her core and her dialogue put into a call beside the plugin's fields.
var hers = []string{"intent", "force", "quote", "manner", "for_minutes", "act", "evidence"}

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
func ReadPack(dir string) (*Pack, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "messages.binpb"))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	p := &Pack{Model: hex.EncodeToString(sum[:])[:16], Verbs: map[string]*Tool{}, byName: map[string]*Tool{}, readings: map[string]reading{}}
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
	if p.limits, err = readBounds(filepath.Join(dir, "bounds.options"), files); err != nil {
		return nil, err
	}
	var t toolsFile
	if err := strict(filepath.Join(dir, "tools.yaml"), &t); err != nil {
		return nil, err
	}
	var why []error
	no := func(f string, a ...any) { why = append(why, fmt.Errorf(f, a...)) }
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
	matches := func(at string, in map[string][]string) match {
		m := match{}
		for f, vs := range in {
			d := enumField(p.State.Reply, f)
			if d == nil {
				no("%s: the state has no enum field %q", at, f)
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
			x.Sent = &Sent{While: matches(x.Name+": sent.while", s.While), OK: matches(x.Name+": sent.ok", s.OK),
				Within: time.Duration(s.WithinMS) * time.Millisecond}
			if x.Read {
				no("%s: it only reads, so nothing of it is sent", x.Name)
			}
			if x.Sent.Within <= 0 || x.Sent.Within > maxWithin {
				no("%s: sent.within_ms from 1 to %d", x.Name, maxWithin.Milliseconds())
			}
			if s.Say != "" {
				if x.Sent.Say = enumField(p.State.Reply, s.Say); x.Sent.Say == nil {
					no("%s: sent.say: the state has no enum field %q", x.Name, s.Say)
				}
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
		d := enumField(p.State.Reply, r.Field)
		if p.Verbs[verb] == nil || d == nil {
			why = append(why, fmt.Errorf("readings.yaml: %s: no such deed, or the state has no enum field %q", verb, r.Field))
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
func (p *Pack) Atoms(verb string, state protoreflect.Message) []string {
	r, ok := p.readings[verb]
	if !ok {
		return nil
	}
	if a, ok := r.atoms[state.Get(r.field).Enum()]; ok {
		return a
	}
	return r.other
}

// Sounds: the plugin's state is one in which it is heard: readings.yaml's sounds says in which. Without that key it is
// never heard. (An atom of its rules named "sounding" says nothing here: that was a name with a second job.)
func (p *Pack) Sounds(state protoreflect.Message) bool {
	return p.sounds != nil && p.sounds.of(state)
}

// Words is a message as her model reads it: JSON of what is set, enums by the author's names, without the stamp. A
// plain number is always there: 0 is a value (0 degrees, 0 mm of rain), and on the wire it is not "set". What is not
// known is a list with no element (Artheia has no optional), so a number left out would be read as not known.
func Words(m protoreflect.Message) string {
	b, err := json.Marshal(plain(m))
	if err != nil {
		return "{}"
	}
	if len(b) > maxAnswer {
		return fmt.Sprintf(`{"error":"the answer is too long to read (%d bytes)"}`, len(b))
	}
	return string(b)
}

func plain(m protoreflect.Message) map[string]any {
	out := map[string]any{}
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if f.Message() != nil && f.Message().FullName() == stampType {
			return true
		}
		one := func(v protoreflect.Value) any {
			switch {
			case f.Enum() != nil:
				return enumName(f.Enum(), v.Enum())
			case f.Message() != nil:
				return plain(v.Message())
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
		if _, said := out[string(f.Name())]; said || f.IsList() || f.IsMap() || f.HasPresence() || !number(f.Kind()) {
			continue
		}
		out[string(f.Name())] = m.Get(f).Interface()
	}
	return out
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
