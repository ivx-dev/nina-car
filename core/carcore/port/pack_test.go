package port

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
)

var update = flag.Bool("update", false, "write the digest of the test plugin's rules")

const radioDir = "testdata/web-radio"

// changed is a copy of the test plugin with one text of one of its files replaced.
func changed(t *testing.T, file, old, new string) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "web-radio")
	if out, err := exec.Command("cp", "-r", radioDir, d).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if file == "" {
		return d
	}
	b, err := os.ReadFile(filepath.Join(d, file))
	if err != nil || !strings.Contains(string(b), old) {
		t.Fatalf("%s has no %q (%v)", file, old, err)
	}
	if err := os.WriteFile(filepath.Join(d, file), []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func radioPack(t *testing.T) *Pack {
	t.Helper()
	p, err := ReadPack(filepath.Join(radioDir, "nina"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The digest beside the rules is theirs (go test -run Digest -update after build-rules.sh).
func TestTheDigestIsTheRules(t *testing.T) {
	build := filepath.Join(radioDir, "nina/rules/build")
	got, err := ontolink.Digest(ontolink.Package{Name: "web_radio", Dir: build, Image: filepath.Join(build, "image")})
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		os.WriteFile(filepath.Join(build, "sha256"), []byte(got+"\n"), 0o644)
	}
	if b, _ := os.ReadFile(filepath.Join(build, "sha256")); strings.TrimSpace(string(b)) != got {
		t.Fatalf("sha256 says %q, the rules are %s", b, got)
	}
}

// A request is typed, or goes back in words before anybody is asked.
func TestARequestFitsOrGoesBack(t *testing.T) {
	p := radioPack(t)
	play := p.byName["radio_play"]
	for _, c := range []struct {
		args map[string]any
		want string // "" it fits
	}{
		{map[string]any{"station": "Radio Paradise", "act": "request", "evidence": "play it"}, ""}, // CONTROL
		{map[string]any{"station": strings.Repeat("a", 95)}, ""},                                   // CONTROL: the longest
		{map[string]any{}, "needs"},
		{map[string]any{"station": "  "}, "needs"},
		{map[string]any{"station": "x", "volume": 3}, `takes no "volume"`},
		{map[string]any{"station": 7}, "station"},
		{map[string]any{"station": strings.Repeat("a", 96)}, "longer than 95"},
		{map[string]any{"station": strings.Repeat("ä", 48)}, "longer than 95"}, // bytes, not letters
	} {
		m, err := p.Request(play, c.args)
		if c.want == "" && (err != nil || m == nil) || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%v: %v, want %q", c.args, err, c.want)
		}
	}
	s := p.Schema(play)
	st := s["properties"].(map[string]any)["station"].(map[string]any)
	if st["type"] != "string" || st["maxLength"] != 95 || s["required"].([]string)[0] != "station" {
		t.Errorf("schema %v", s)
	}
}

// How a plugin's own service does (its stamp's link) is hers to read when it is news: in words she can say, where
// the stamp stood. Not said, or well: nothing, as before. Nothing else of the stamp is read.
func TestTheStampsLinkInHerWords(t *testing.T) {
	p := radioPack(t)
	d := p.State.Reply.Fields()
	stampOf := func(link string) *dynamicpb.Message {
		s := dynamicpb.NewMessage(p.State.Reply)
		st := s.Mutable(d.ByName("stamp")).Message()
		sf := st.Descriptor().Fields()
		st.Set(sf.ByName("start"), protoreflect.ValueOfString("s1"))
		st.Set(sf.ByName("revision"), protoreflect.ValueOfUint64(7))
		st.Set(sf.ByName("active"), protoreflect.ValueOfBool(true))
		if link != "" {
			st.Set(sf.ByName("link"), valueOf(enumValue(sf.ByName("link").Enum(), link)))
		}
		x := d.ByName(protoName("phase"))
		s.Set(x, valueOf(enumValue(x.Enum(), "RADIO_STOPPED")))
		return s
	}
	said := map[string]string{}
	for link, begins := range map[string]string{
		"": "", "PLUGIN_LINK_UNKNOWN": "", "PLUGIN_LINK_WELL": "",
		"PLUGIN_LINK_UNSET": "not set up: ", "PLUGIN_LINK_UNSIGNED": "signed out: ",
		"PLUGIN_LINK_UNREACHABLE": "no answer: ", "PLUGIN_LINK_REFUSED": "refused: ",
	} {
		var got map[string]any
		w := words(stampOf(link).ProtoReflect(), saidHow{})
		if err := json.Unmarshal([]byte(w), &got); err != nil {
			t.Fatalf("%s: %q: %v", link, w, err)
		}
		service, _ := got["service"].(string)
		if got["phase"] != "RADIO_STOPPED" || !strings.HasPrefix(service, begins) || (begins == "") != (service == "") ||
			(begins == "" && len(got) != 1) || (begins != "" && len(got) != 2) {
			t.Errorf("link %q: she reads %s, want service beginning %q and nothing else of the stamp", link, w, begins)
		}
		if link == "PLUGIN_LINK_UNSET" && (strings.Contains(service, "never") || strings.Contains(service, "yes")) {
			t.Errorf("not set up is no word on the person's yes, and not 'never': %q", service)
		}
		if service != "" && said[service] != "" {
			t.Errorf("%s and %s read alike: %q", link, said[service], service)
		}
		said[service] = link
	}
}

// What her model and her rules read of a state: the author's names, no stamp.
func TestAStateInWordsAndAtoms(t *testing.T) {
	p := radioPack(t)
	d := p.State.Reply.Fields()
	s := dynamicpb.NewMessage(p.State.Reply)
	set := func(f, v string) { x := d.ByName(protoName(f)); s.Set(x, valueOf(enumValue(x.Enum(), v))) }
	s.Mutable(d.ByName("stamp"))
	set("phase", "RADIO_STOPPED")
	set("problem", "RADIO_STATION_NO_SOUND")
	if w := words(s, saidHow{}); w != `{"phase":"RADIO_STOPPED","problem":"RADIO_STATION_NO_SOUND"}` {
		t.Error(w)
	}
	if a := p.Atoms("RADIO_STOP", s); len(a) != 1 || a[0] != "quiet" {
		t.Error(a)
	}
	set("phase", "RADIO_PLAYING")
	if a := p.Atoms("RADIO_STOP", s); len(a) != 1 || a[0] != "sounding" {
		t.Error(a)
	}
	if a := p.Atoms("RADIO_PLAY", s); a != nil {
		t.Error(a)
	}
}

// A plain number that is 0 is said (0 degrees is a temperature, and not "set" on the wire); a list with no element,
// an empty text and a value 0 of an enum are left out, as before; also inside a message of a list.
func TestANumberThatIsZeroIsSaid(t *testing.T) {
	str, f32, u32, msg := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), descriptorpb.FieldDescriptorProto_TYPE_FLOAT.Enum(),
		descriptorpb.FieldDescriptorProto_TYPE_UINT32.Enum(), descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	one, many := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	field := func(name string, n int32, k *descriptorpb.FieldDescriptorProto_Type, l *descriptorpb.FieldDescriptorProto_Label, of string) *descriptorpb.FieldDescriptorProto {
		f := &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(n), Type: k, Label: l}
		if of != "" {
			f.TypeName = proto.String(of)
		}
		return f
	}
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("t.proto"), Package: proto.String("t"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Step"), Field: []*descriptorpb.FieldDescriptorProto{
				field("celsius", 1, f32, one, ""), field("hours", 2, u32, one, ""), field("words", 3, str, one, ""), field("rain", 4, f32, many, "")}},
			{Name: proto.String("Ahead"), Field: []*descriptorpb.FieldDescriptorProto{
				field("age_minutes", 1, u32, one, ""), field("steps", 2, msg, many, ".t.Step")}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	step, ahead := file.Messages().ByName("Step"), file.Messages().ByName("Ahead")
	s := dynamicpb.NewMessage(step)
	if w := words(s, saidHow{}); w != `{"celsius":0,"hours":0}` {
		t.Errorf("a step at 0 degrees: %s", w)
	}
	s.Set(step.Fields().ByName("celsius"), protoreflect.ValueOfFloat32(-3.5))
	s.Set(step.Fields().ByName("words"), protoreflect.ValueOfString("snow"))
	s.Mutable(step.Fields().ByName("rain")).List().Append(protoreflect.ValueOfFloat32(0))
	if w := words(s, saidHow{}); w != `{"celsius":-3.5,"hours":0,"rain":[0],"words":"snow"}` { // CONTROL: what is set, as it was
		t.Errorf("a step: %s", w)
	}
	a := dynamicpb.NewMessage(ahead)
	a.Mutable(ahead.Fields().ByName("steps")).List().Append(protoreflect.ValueOfMessage(dynamicpb.NewMessage(step)))
	if w := words(a, saidHow{}); w != `{"age_minutes":0,"steps":[{"celsius":0,"hours":0}]}` {
		t.Errorf("inside a list: %s", w)
	}
}

// The plugin's messages.binpb has the shared package as Nina has it: made from the same file of ivx.
func TestTheSharedMessagesAreHers(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(radioDir, "nina/messages.binpb"))
	if err != nil {
		t.Fatal(err)
	}
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(b, &set); err != nil {
		t.Fatal(err)
	}
	hers := protodesc.ToFileDescriptorProto(ivx.File_system_ivx_plugin_ivx_plugin_proto)
	for _, f := range set.File {
		if f.GetPackage() == hers.GetPackage() {
			if !proto.Equal(f, hers) {
				t.Errorf("the plugin's:\n%v\nhers:\n%v", f, hers)
			}
			return
		}
	}
	t.Error("it does not have the package")
}

// A value is found by its name in the .proto and as the .art has it, and means the same.
func TestAValueByEitherName(t *testing.T) {
	short, err := ReadPack(filepath.Join(changed(t, "nina/tools.yaml", "ok: {phase: [RadioPhase_RADIO_PLAYING]}", "ok: {phase: [RADIO_PLAYING]}"), "nina"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*Pack{short, radioPack(t)} {
		s := dynamicpb.NewMessage(p.State.Reply)
		f := p.State.Reply.Fields().ByName("phase")
		ok := p.byName["radio_play"].Sent.OK
		if s.Set(f, valueOf(enumValue(f.Enum(), "RADIO_STARTING"))); ok.of(s) {
			t.Error("starting is taken for playing")
		}
		if s.Set(f, valueOf(enumValue(f.Enum(), "RADIO_PLAYING"))); !ok.of(s) {
			t.Error("playing is not seen")
		}
	}
}

// A fault anywhere in nina/, and nothing of it is used.
func TestAFaultyPackIsRefused(t *testing.T) {
	if _, err := ReadPack(filepath.Join(changed(t, "", "", ""), "nina")); err != nil {
		t.Fatalf("CONTROL: %v", err)
	}
	for _, c := range []struct{ file, old, new, want string }{
		{"nina/tools.yaml", "request: RadioPlay", "request: RadioSing", "RadioSing"},
		{"nina/tools.yaml", "description: Another station. Only while the radio is on.", "description: ''", "no description"},
		{"nina/tools.yaml", "deadline_ms: 1000", "deadline_ms: 9000", "deadline_ms"},
		{"nina/tools.yaml", "ok: {phase: [RadioPhase_RADIO_PLAYING]}", "ok: {phase: [RADIO_LOUD]}", "RADIO_LOUD"},
		{"nina/tools.yaml", "ok: {phase: [RadioPhase_RADIO_PLAYING]}", "ok: {}", "names no field"},
		{"nina/tools.yaml", "ok: {phase: [RadioPhase_RADIO_PLAYING]}", "ok: {phase: []}", "with no value"},
		{"nina/tools.yaml", "say: problem", "say: trouble", "trouble"},
		{"nina/tools.yaml", "name: radio_stop\n", "name: radio_mute\n", "RADIO_MUTE"}, // no verb of its rules
		{"nina/tools.yaml", "name: radio_stop\n", "name: radio_next\n", "twice"},
		{"nina/tools.yaml", "reply: RadioAnswer", "reply: RadioState", "reason"},
		{"nina/tools.yaml", "fields: {station: {required", "fields: {channel: {required", "channel"},
		{"nina/tools.yaml", "read: true", "reads: true", "reads"},
		{"nina/readings.yaml", "RADIO_STOPPED", "RADIO_OFF", "RADIO_OFF"},
		{"nina/bounds.options", "RadioPlay.station", "RadioPlay.channel", "channel"},
		{"nina/prompt.md", "# The radio", strings.Repeat("a", 2048), "more than 2048"},
	} {
		if _, err := ReadPack(filepath.Join(changed(t, c.file, c.old, c.new), "nina")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s with %q: %v, want %q", c.file, c.new, err, c.want)
		}
	}
}

// Every tool and verb begins with the plugin's one prefix: the ledger's when it is given, else the first tool's.
func TestOnePrefixForItsToolsAndVerbs(t *testing.T) {
	read := func(dir string) *Pack {
		t.Helper()
		p, err := ReadPack(filepath.Join(dir, "nina"))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := read(changed(t, "", "", ""))
	for _, want := range []string{"", "radio"} {
		if got, err := p.Prefix(want); err != nil || got != "radio" { // CONTROL
			t.Fatalf("Prefix(%q) = %q, %v", want, got, err)
		}
	}
	if _, err := p.Prefix("web"); err == nil || !strings.Contains(err.Error(), "radio_play does not begin with the plugin's prefix, web_") ||
		!strings.Contains(err.Error(), "RADIO_STOP") { // the ledger says another: every tool and every verb named
		t.Errorf("another prefix: %v", err)
	}
	for _, bad := range []string{"Radio", "radio_", "web-radio", "9radio"} {
		if _, err := p.Prefix(bad); err == nil || !strings.Contains(err.Error(), "the prefix") {
			t.Errorf("the prefix %q: %v", bad, err)
		}
	}
	p.Tools = append(p.Tools, &Tool{Name: "tuner_scan"}) // one tool of another prefix
	if _, err := p.Prefix(""); err == nil || !strings.Contains(err.Error(), "tuner_scan") || strings.Contains(err.Error(), "radio_play") {
		t.Errorf("a tool of another prefix: %v", err)
	}
	p.Tools = p.Tools[:len(p.Tools)-1]
	p.Named = append(p.Named, "RADIO_") // the prefix alone names nothing
	if _, err := p.Prefix("radio"); err == nil || !strings.Contains(err.Error(), "RADIO_ ") {
		t.Errorf("the prefix alone: %v", err)
	}
}

// Nothing of nina/ may lack.
func TestAPackThatLacksAPartIsRefused(t *testing.T) {
	for _, f := range []string{"messages.binpb", "bounds.options", "tools.yaml", "readings.yaml", "prompt.md", "rules/intent.yaml"} {
		d := changed(t, "", "", "")
		if err := os.Remove(filepath.Join(d, "nina", f)); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadPack(filepath.Join(d, "nina")); err == nil {
			t.Errorf("without %s it is taken", f)
		}
	}
	d := changed(t, "", "", "")
	os.WriteFile(filepath.Join(d, "nina/readings.yaml"), nil, 0o644)
	os.WriteFile(filepath.Join(d, "nina/rules/host.yaml"), nil, 0o644)
	if _, err := ReadPack(filepath.Join(d, "nina")); err != nil { // rules that read nothing
		t.Error(err)
	}
}

// What readings.yaml gives its rules for a verb is one of the sets rules/host.yaml has for it. Revisor's finding 7:
// "*": [playing] for [sounding] was taken, and "stop" was then refused every time with words that said nothing of it.
func TestReadingsAreHeldToTheSetsOfItsRules(t *testing.T) {
	for _, c := range []struct{ name, file, old, new, want string }{
		{"an atom its rules do not have", "nina/readings.yaml", `"*": [sounding]`, `"*": [playing]`, "[playing], which is none of the sets"},
		{"two atoms where a set has one", "nina/readings.yaml", `"*": [sounding]`, `"*": [sounding, quiet]`, "none of the sets"},
		{"a set its rules read, and nothing given", "nina/rules/host.yaml", "RADIO_STOP: [[sounding], [quiet]]",
			"RADIO_STOP: [[sounding], [quiet]]\n    RADIO_PLAY: [[sounding]]", "for RADIO_PLAY (rules/host.yaml), and it gives them nothing"},
		{"one atom of a set of two", "nina/rules/host.yaml", "RADIO_STOP: [[sounding], [quiet]]", "RADIO_STOP: [[sounding, loud], [quiet]]", "none of the sets"},
		{"a verb its rules read nothing for", "nina/rules/host.yaml", "RADIO_STOP: [[sounding], [quiet]]", "RADIO_PLAY: [[sounding]]", "none of the sets"},
	} {
		_, err := ReadPack(filepath.Join(changed(t, c.file, c.old, c.new), "nina"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := ReadPack(filepath.Join(changed(t, "nina/readings.yaml", `"*": [sounding]`, `"*": [ sounding ]`), "nina")); err != nil {
		t.Errorf("CONTROL, the same set written another way: %v", err)
	}
}

// In which state it is heard is said by its own key. Without the key it is never heard: the atom of its rules named
// "sounding" says nothing of it.
func TestWhatIsHeardHasItsOwnKey(t *testing.T) {
	heard := func(p *Pack, phase string) bool {
		d := p.State.Reply.Fields()
		s := dynamicpb.NewMessage(p.State.Reply)
		x := d.ByName("phase")
		s.Set(x, valueOf(enumValue(x.Enum(), phase)))
		return p.Sounds(s)
	}
	p := radioPack(t)
	if heard(p, "RADIO_STARTING") || heard(p, "RADIO_STOPPED") || !heard(p, "RADIO_PLAYING") {
		t.Errorf("with the key: starting %v, stopped %v, playing %v", heard(p, "RADIO_STARTING"), heard(p, "RADIO_STOPPED"), heard(p, "RADIO_PLAYING"))
	}
	old, err := ReadPack(filepath.Join(changed(t, "nina/readings.yaml", "sounds: {phase: [RadioPhase_RADIO_PLAYING]}", ""), "nina"))
	if err != nil {
		t.Fatal(err)
	}
	if heard(old, "RADIO_STARTING") || heard(old, "RADIO_PLAYING") || heard(old, "RADIO_STOPPED") {
		t.Errorf("without the key it is heard: starting %v, playing %v", heard(old, "RADIO_STARTING"), heard(old, "RADIO_PLAYING"))
	}
	if a := old.Atoms("RADIO_STOP", func() protoreflect.Message {
		s := dynamicpb.NewMessage(old.State.Reply)
		x := old.State.Reply.Fields().ByName("phase")
		s.Set(x, valueOf(enumValue(x.Enum(), "RADIO_PLAYING")))
		return s
	}()); len(a) != 1 || a[0] != "sounding" {
		t.Errorf("CONTROL: its rules still read sounding: %v", a)
	}
	for _, c := range []struct{ new, want string }{
		{"sounds: {phase: [RadioPhase_RADIO_LOUD]}", `sounds: phase has no value "RadioPhase_RADIO_LOUD"`},
		{"sounds: {volume: [RadioPhase_RADIO_PLAYING]}", `sounds: the state has no enum field "volume"`},
		{"sounds: {phase: []}", "sounds: phase with no value"},
		{"sounds: {}", "sounds: it names no field"},
	} {
		_, err := ReadPack(filepath.Join(changed(t, "nina/readings.yaml", "sounds: {phase: [RadioPhase_RADIO_PLAYING]}", c.new), "nina"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.new, err)
		}
	}
}

// Whether a tool only reads is the model's word alone: the services in messages.binpb, written by the plugin's build
// from `// reads` on an operation. A read is called with nobody asked, so a word in tools.yaml makes none
// (revisor, s-9421bfa0 step 4, finding 1: radio_next written as a read was carried out with her director not asked).
func TestWhatOnlyReadsIsTheModelsWord(t *testing.T) {
	reads := func(p *Pack) string {
		var out []string
		for _, x := range p.Tools {
			if x.Read {
				out = append(out, x.Name)
			}
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	const want = "radio_now radio_stations"
	if got := reads(radioPack(t)); got != want {
		t.Fatalf("the test plugin's reads: %q, want %q", got, want)
	}
	// the word taken out of tools.yaml: the same two are reads, and the deeds are deeds
	d := changed(t, "nina/tools.yaml", "    read: true\n", "")
	b, _ := os.ReadFile(filepath.Join(d, "nina/tools.yaml"))
	without := strings.ReplaceAll(string(b), "    read: true\n", "")
	if err := os.WriteFile(filepath.Join(d, "nina/tools.yaml"), []byte(without), 0o644); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(without, "read:") {
		t.Fatal("the test's own change left a read: in tools.yaml")
	}
	p, err := ReadPack(filepath.Join(d, "nina"))
	if err != nil {
		t.Fatal(err)
	}
	if got := reads(p); got != want {
		t.Errorf("without the word in tools.yaml: %q, want %q", got, want)
	}
	// the word against the model: refused, either way
	for _, c := range []struct{ name, old, new, want string }{
		{"a deed written as a read", "    description: Stop the radio.\n", "    description: Stop the radio.\n    read: true\n",
			"radio_stop: tools.yaml says `read: true`, and by the model its operation is a deed"},
		{"a read written as a deed", "    description: The stations it has.\n    read: true\n", "    description: The stations it has.\n    read: false\n",
			"radio_stations: tools.yaml says `read: false`, and by the model its operation only reads"},
	} {
		_, err := ReadPack(filepath.Join(changed(t, "nina/tools.yaml", c.old, c.new), "nina"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// the model changed: what it says is what she goes by
	model := func(change func(set *descriptorpb.FileDescriptorSet)) (*Pack, error) {
		d := changed(t, "", "", "")
		at := filepath.Join(d, "nina/messages.binpb")
		raw, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		set := &descriptorpb.FileDescriptorSet{}
		if err := proto.Unmarshal(raw, set); err != nil {
			t.Fatal(err)
		}
		change(set)
		if raw, err = proto.Marshal(set); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return ReadPack(filepath.Join(d, "nina"))
	}
	method := func(set *descriptorpb.FileDescriptorSet, name string) *descriptorpb.MethodDescriptorProto {
		for _, f := range set.File {
			for _, sv := range f.Service {
				for _, m := range sv.Method {
					if m.GetName() == name {
						return m
					}
				}
			}
		}
		t.Fatalf("the test plugin's model has no operation %s", name)
		return nil
	}
	for _, c := range []struct {
		name   string
		change func(set *descriptorpb.FileDescriptorSet)
		want   string
	}{
		{"built before its build wrote the services", func(set *descriptorpb.FileDescriptorSet) {
			for _, f := range set.File {
				f.Service = nil
			}
		}, "messages.binpb has no services of system_web_radio"},
		{"the mark taken off Now", func(set *descriptorpb.FileDescriptorSet) { method(set, "Now").Options = nil },
			"state: RadioNow is not the request of an operation that only reads"},
		{"the mark taken off List", func(set *descriptorpb.FileDescriptorSet) { method(set, "List").Options = nil },
			"radio_stations: tools.yaml says `read: true`, and by the model its operation is a deed"},
		{"an operation taken out", func(set *descriptorpb.FileDescriptorSet) {
			method(set, "Stop").InputType = proto.String(".system_web_radio.RadioNext")
		},
			"radio_stop: RadioStop is the request of no operation in the model's services"},
		{"one request for two operations that differ", func(set *descriptorpb.FileDescriptorSet) {
			method(set, "Next").InputType = proto.String(".system_web_radio.RadioList")
		}, "radio_stations: RadioList is the request of an operation that only reads and of one that does not"},
	} {
		if _, err := model(c.change); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// A deed marked as a read in the model: a read for her, so what the other files say of it as a deed (its reading,
	// what is sent) no longer fits, and the pack is refused. And the model's hash is another: the node says the old one.
	_, err = model(func(set *descriptorpb.FileDescriptorSet) {
		method(set, "Stop").Options = &descriptorpb.MethodOptions{IdempotencyLevel: descriptorpb.MethodOptions_NO_SIDE_EFFECTS.Enum()}
	})
	if err == nil || !strings.Contains(err.Error(), "RADIO_STOP: no such deed") {
		t.Errorf("Stop marked in the model: %v", err)
	}
	if _, err := model(func(*descriptorpb.FileDescriptorSet) {}); err != nil {
		t.Errorf("CONTROL, the model written out again unchanged: %v", err)
	}
}

// The record: a name of the image is the image's, whatever is in it; a number is given once; each is said.
func TestTheRecord(t *testing.T) {
	image := filepath.Dir(changed(t, "", "", ""))
	same := filepath.Dir(changed(t, "plugin.yaml", "0.1.0", "9"))
	number := filepath.Dir(changed(t, "plugin.yaml", "name: web-radio", "name: other"))
	os.Rename(filepath.Join(number, "web-radio"), filepath.Join(number, "other"))
	folder := filepath.Dir(changed(t, "plugin.yaml", "name: web-radio", "name: third"))
	os.Rename(filepath.Join(folder, "web-radio"), filepath.Join(folder, "fourth"))
	none := filepath.Dir(changed(t, "plugin.yaml", "id: 1", "id: 0"))
	got, why := ReadRecord([]string{image, same, number, folder, "/nowhere"})
	if len(got) != 1 || got[0].Version != "0.1.0" || got[0].Rules() != "web_radio" || got[0].Title != "Web Radio" {
		t.Fatalf("%+v", got)
	}
	if s := strings.Join(why, "\n"); len(why) != 3 || !strings.Contains(s, "there already") || !strings.Contains(s, "web-radio's") || !strings.Contains(s, "its folder's is not") {
		t.Fatal(s)
	}
	// the image's is refused, or has nothing for her: the installed one still does not stand in for it
	bare := filepath.Dir(changed(t, "", "", ""))
	os.RemoveAll(filepath.Join(bare, "web-radio", "nina"))
	for _, first := range []string{none, bare} {
		if got, why := ReadRecord([]string{first, same}); len(got) != 0 {
			t.Errorf("%+v %v", got, why)
		}
	}
	if got, _ := ReadRecord([]string{same}); len(got) != 1 { // CONTROL
		t.Error("alone it is not taken")
	}
}

// IVI Core's rule for the two roots, on the cases of its own test (ivx-hmi tests/plugin/manifest_check.cpp).
func TestTheRoots(t *testing.T) {
	here := machines[runtime.GOARCH]
	image := "build: agl-1\nmachine: " + here + "\nqt: 6.12.0\nfacilities: [ivx-view/1]\nplugins: {install: true, listing: {repo: a/b, commit: " + strings.Repeat("a", 40) + "}}\n"
	f := filepath.Join(t.TempDir(), "platform.yaml")
	for _, c := range []struct {
		old, new, why string
		both          bool
	}{
		{"", "", "", true}, // CONTROL
		{"install: true", "install: false", "", false},
		{image[strings.Index(image, "plugins:"):], "", "", false},
		{"install: true", "install: yes", "true or false", false},
		{"install: true, ", "", "true or false", false},
		{"machine: " + here, "machine: riscv", "not this one's", false},
		{"qt: 6.12.0", "qt: 6.12", "qt is not valid", false},
		{"build: agl-1\n", "", "build is missing", false},
		{strings.Repeat("a", 40), "main", "listing is not valid", false},
		{"a/b", "https://a/b", "listing is not valid", false},
		{"build:", "extra: 1\nbuild:", "extra", false},
	} {
		os.WriteFile(f, []byte(strings.Replace(image, c.old, c.new, 1)), 0o644)
		got, why := Roots("i", "v", f)
		if (len(got) == 2) != c.both || got[0] != "i" || (why != nil) != (c.why != "") || why != nil && !strings.Contains(why.Error(), c.why) {
			t.Errorf("%q: %v, %v", c.new, got, why)
		}
	}
	if got, why := Roots("i", "v", "/nowhere"); len(got) != 1 || why == nil {
		t.Error(got, why)
	}
}

// A plugin that only reads says what class of hers its tools read: about: at the top of tools.yaml for all of them,
// and on a tool that reads another. A plugin with rules says none: its port says it. (revisor's line, s-249cf2bd.)
func TestWhatAPluginThatOnlyReadsIsAbout(t *testing.T) {
	put := func(d, old, new string) {
		t.Helper()
		f := filepath.Join(d, "nina", "tools.yaml")
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), old) {
			t.Fatalf("tools.yaml has no %q (%v)", old, err)
		}
		if err := os.WriteFile(f, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(d string) (*Pack, error) { return ReadPack(filepath.Join(d, "nina")) }
	d := readsOnly(t)
	if p, err := read(d); err != nil || len(p.About) != 0 || p.byName["radio_now"].About != "" {
		t.Fatalf("CONTROL, none said: %v, %v", p, err)
	}
	put(d, "state:", "about: music\nstate:")
	p, err := read(d)
	if err != nil || !slices.Equal(p.About, []string{"music"}) || p.byName["radio_now"].About != "music" || p.byName["radio_stations"].About != "music" {
		t.Fatalf("about: at the top: %+v, %v", p, err)
	}
	put(d, "  - name: radio_stations\n", "  - name: radio_stations\n    about: feed\n")
	p, err = read(d)
	if err != nil || !slices.Equal(p.About, []string{"music", "feed"}) || p.byName["radio_now"].About != "music" || p.byName["radio_stations"].About != "feed" {
		t.Fatalf("a tool that reads another class: %+v, %v", p, err)
	}
	// a read of what is said of the world answers anything: made on a question or a request alone (AskedClasses)
	if p.byName["radio_now"].Asked || p.byName["radio_stations"].Asked {
		t.Fatalf("CONTROL: a read of music or a feed is asked of nobody's act: %+v", p.byName)
	}
	put(d, "    about: feed\n", "    about: statement\n")
	if p, err = read(d); err != nil || !p.byName["radio_stations"].Asked || p.byName["radio_now"].Asked {
		t.Fatalf("a read of statements: %+v, %v", p.byName["radio_stations"], err)
	}
	put(d, "    about: statement\n", "    about: The News\n")
	if _, err = read(d); err == nil || !strings.Contains(err.Error(), `radio_stations: about: "The News" is no name of a class`) {
		t.Errorf("a word that is no name: %v", err)
	}
	// a plugin with rules: its port says what its tools are about
	d = changed(t, "", "", "")
	put(d, "state:", "about: music\nstate:")
	if _, err = read(d); err == nil || !strings.Contains(err.Error(), "about: music, and the plugin has nina/rules: its port says what its tools are about") {
		t.Errorf("about: at the top of a plugin with rules: %v", err)
	}
	d = changed(t, "", "", "")
	put(d, "  - name: radio_now\n", "  - name: radio_now\n    about: music\n")
	if _, err = read(d); err == nil || !strings.Contains(err.Error(), "radio_now: about: music, and the plugin has nina/rules") {
		t.Errorf("about: on a tool of a plugin with rules: %v", err)
	}
}
