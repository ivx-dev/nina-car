package port

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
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

// What her model and her rules read of a state: the author's names, no stamp.
func TestAStateInWordsAndAtoms(t *testing.T) {
	p := radioPack(t)
	d := p.State.Reply.Fields()
	s := dynamicpb.NewMessage(p.State.Reply)
	set := func(f, v string) { x := d.ByName(protoName(f)); s.Set(x, valueOf(enumValue(x.Enum(), v))) }
	s.Mutable(d.ByName("stamp"))
	set("phase", "RADIO_STOPPED")
	set("problem", "RADIO_STATION_NO_SOUND")
	if w := Words(s); w != `{"phase":"RADIO_STOPPED","problem":"RADIO_STATION_NO_SOUND"}` {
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
		{"nina/tools.yaml", "description: Another station.", "description: ''", "no description"},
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
	} {
		if _, err := ReadPack(filepath.Join(changed(t, c.file, c.old, c.new), "nina")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s with %q: %v, want %q", c.file, c.new, err, c.want)
		}
	}
}

// The record: the image's plugin stays when an installed one has its name or its number, and each is said.
func TestTheRecord(t *testing.T) {
	image := filepath.Dir(changed(t, "", "", ""))
	same := filepath.Dir(changed(t, "plugin.yaml", "0.1.0", "9"))
	number := filepath.Dir(changed(t, "plugin.yaml", "name: web-radio", "name: other"))
	none := filepath.Dir(changed(t, "plugin.yaml", "id: 1", "id: 0"))
	got, why := ReadRecord([]string{image, same, number, none, "/nowhere"})
	if len(got) != 1 || got[0].Version != "0.1.0" || got[0].Rules() != "web_radio" || got[0].Title != "Web Radio" {
		t.Fatalf("%+v", got)
	}
	if s := strings.Join(why, "\n"); len(why) != 3 || !strings.Contains(s, "there already") || !strings.Contains(s, "web-radio's") || !strings.Contains(s, "1 to 65535") {
		t.Fatal(s)
	}
}
