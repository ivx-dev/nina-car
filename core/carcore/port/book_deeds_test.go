package port

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	"google.golang.org/protobuf/proto"
)

// The supplied packages contain rules only. Borrow the test nodes' state
// protocols (a single operation, or one per thing). Only the node is scripted.
type bookDeed struct {
	domain, tool, words, kind, ready, blocked string
}

var bookDeeds = []bookDeed{
	{"web_radio", "radio_next", "Play another station.", "", "sounding", "quiet"},
	{"phone", "phone_redial", "Ring again.", "", "line(free)", "line(busy)"},
	{"screen", "screen_fold", "Fold the screen.", "", "", ""},
	{"navigation", "navigation_go", "Guide us to the gallery.", "navigation_guidance", "way(ready)", "way(no_map)"},
	{"cabin_management", "cabin_open", "Open the window.", "cabin_opening", "reach(free)", "reach(barred)"},
}

func bookPack(t *testing.T, d bookDeed) string {
	t.Helper()
	var src string
	for _, p := range filepath.SplitList(os.Getenv("CAR_PLUGINS")) {
		if filepath.Base(p) == d.domain {
			src = p
		}
	}
	if src == "" {
		t.Fatal("missing rule package", d.domain)
	}
	dir := t.TempDir()
	name := strings.ReplaceAll(d.domain, "_", "-")
	folder := filepath.Join(dir, name, "nina")
	rules := filepath.Join(folder, "rules")
	build := filepath.Join(rules, "build")
	if err := os.MkdirAll(build, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path string, data []byte) {
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	copyFile := func(from, to string) {
		b, e := os.ReadFile(from)
		if e != nil {
			t.Fatal(e)
		}
		write(to, b)
	}
	write(filepath.Join(dir, name, "plugin.yaml"), []byte("name: "+name+"\nid: 1\nversion: 0.1.0\ntargets: [ivx]\n"))
	tmp := t.TempDir()
	pkg := filepath.Join(tmp, d.domain)
	if err := os.Mkdir(pkg, 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"domain.yaml", "host.yaml", "intent.yaml", "port.llp", d.domain + ".llp"} {
		copyFile(filepath.Join(src, f), filepath.Join(pkg, f))
		if f == "intent.yaml" || f == "host.yaml" {
			copyFile(filepath.Join(src, f), filepath.Join(rules, f))
			copyFile(filepath.Join(src, f), filepath.Join(build, f))
		}
	}
	compile := func(args ...string) []byte {
		c := exec.Command(os.Getenv("METISC"), args...)
		c.Dir = tmp
		c.Env = append(os.Environ(), "METIS_HOME="+os.Getenv("R"))
		b, e := c.Output()
		if e != nil {
			if exit, ok := e.(*exec.ExitError); ok {
				t.Fatalf("%v: %s %s", e, b, exit.Stderr)
			}
			t.Fatal(e)
		}
		return b
	}
	out := compile("--link", d.domain)
	images, _ := filepath.Glob(filepath.Join(pkg, "build", "*.image.v-*"))
	if len(images) != 1 {
		t.Fatalf("image: %s", out)
	}
	image := filepath.Join(build, "image")
	if err := os.Rename(images[0], image); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(image, "image.lock"))
	write(filepath.Join(build, "port.rows"), compile("--rows", filepath.Join(pkg, "port.llp")))
	sum, err := ontolink.Digest(ontolink.Package{Name: d.domain, Dir: build, Image: image})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(build, "sha256"), []byte(sum))
	node := "testdata/web-radio/nina"
	schema := `form: 2
state: {request: RadioNow, reply: RadioState}
tools:
  - name: %s
    description: %s
    request: RadioNext
    reply: RadioAnswer
    deadline_ms: 200
    sent:
      while: {phase: [RadioPhase_RADIO_STARTING]}
      ok: {phase: [RadioPhase_RADIO_PLAYING]}
      overtaken: {phase: [RadioPhase_RADIO_STOPPED]}
      within_ms: 500
`
	reading := "phase"
	off := "RadioPhase_RADIO_STOPPED"
	if d.kind != "" {
		node = "testthings/test-air/nina"
		schema = `form: 2
state: {request: AirNow, reply: AirState}
things: {field: zones, key: name, kind: ` + d.kind + `}
tools:
  - name: %s
    description: %s
    request: AirOff
    reply: AirAnswer
    thing: zone
    fields: {zone: {required: true, description: "which item"}}
    deadline_ms: 200
    sent:
      while: {set_phase: [AirPhase_AIR_ASKED]}
      ok: {set_phase: [AirPhase_AIR_CONFIRMED]}
      overtaken: {set_phase: [AirPhase_AIR_OVERTAKEN]}
      within_ms: 500
`
		reading = "power"
		off = "AirPower_AIR_OFF"
	}
	for _, f := range []string{"messages.binpb", "bounds.options", "prompt.md"} {
		copyFile(filepath.Join(node, f), filepath.Join(folder, f))
	}
	tools := fmt.Sprintf(schema, d.tool, d.words)
	readings := ""
	if d.ready != "" {
		readings = fmt.Sprintf("%s: {field: %s, atoms: {%s: [%q], '*': [%q]}}\n", strings.ToUpper(d.tool), reading, off, d.blocked, d.ready)
	}
	if sibling := map[string]string{"radio_next": "RADIO_STOP", "phone_redial": "PHONE_CALL", "cabin_open": "CABIN_CLOSE"}[d.tool]; sibling != "" {
		tools += fmt.Sprintf(strings.SplitN(schema, "tools:\n", 2)[1], strings.ToLower(sibling), "Other action.")

		readings += strings.Replace(readings, strings.ToUpper(d.tool), sibling, 1)
	}
	write(filepath.Join(folder, "tools.yaml"), []byte(tools))
	write(filepath.Join(folder, "readings.yaml"), []byte(readings))
	return dir
}

func TestBookDeeds(t *testing.T) {
	if os.Getenv("CAR_PLUGINS") == "" || os.Getenv("R") == "" || os.Getenv("METISC") == "" || os.Getenv("CAR_PERSONALITY") == "" {
		t.Skip("needs CAR_PLUGINS, METISC, R (nina-narratives) and CAR_PERSONALITY")
	}
	for _, d := range bookDeeds {
		t.Run(d.domain, func(t *testing.T) {
			root := bookPack(t, d)
			modes := []string{"settled", "refused", "no reply", "late", "manual", "repeat"}
			if d.domain == "navigation" {
				modes = append(modes, "Vera parked", "Felix parked", "Vera driving", "Felix driving")
			}
			for _, mode := range modes {
				t.Run(mode, func(t *testing.T) {
					n := &fakeNode{phase: "RADIO_PLAYING"}
					a := newAir()
					a.zones = []string{"pane"}
					a.power["pane"] = "AIR_ON"
					if mode == "refused" {
						n.phase = "RADIO_STOPPED"
						a.power["pane"] = "AIR_OFF"
					}
					var calls atomic.Int32
					set := func(single, item string) { n.set(single, ""); a.put(a.set, "pane", item) }
					ask := func(ctx context.Context, q, r proto.Message) error {
						name := q.ProtoReflect().Descriptor().Name()
						if name == "RadioNow" {
							return n.ask(ctx, q, r)
						}
						if name == "AirNow" {
							return a.ask(ctx, q, r)
						}
						calls.Add(1)
						if mode == "no reply" {
							<-ctx.Done()
							return ctx.Err()
						}
						set("RADIO_STARTING", "AIR_ASKED")
						return n.ask(ctx, q, r)
					}
					l, h, why := lifeWith(t, ask, &core.Seats{Roles: map[string]string{"": core.Owner, "Vera": core.Owner, "Felix": core.Member}}, root)
					if l == nil {
						t.Fatal(why)
					}
					g := NewGate(func(string, string, any) {}, h.k.NoDeed)
					var call dialoguegate.ToolFunc
					for _, v := range l.a.toolsOf(l.a.plugins[l.inst.ID]) {
						if v.Name == d.tool {
							_, call = g.Tool(v)
						}
					}
					if call == nil {
						t.Fatal("missing deed")
					}
					speaker, motion, placed := strings.Cut(mode, " ")
					place := map[string]string{"Vera": dialoguegate.FromWheel, "Felix": dialoguegate.FromElsewhere}[speaker]
					wish := func(turn string) map[string]any {
						g.G.Observe(map[string]any{"ev": "turn", "turn": turn, "text": d.words, "from": place})
						args := map[string]any{"act": "request", "evidence": d.words, dialoguegate.SaidTo: dialoguegate.AddressedHer}
						if d.kind != "" {
							args["zone"] = "pane"
						}
						if mode == "refused" && d.domain == "screen" {
							args[dialoguegate.SaidTo] = dialoguegate.AddressedOther
						}
						return call(context.Background(), args)
					}
					if placed && (motion == "parked" || motion == "driving") {
						h.k.Cfg.Car = func() string { return motion }
						h.k.HeardFrom(speaker)
					}
					got := wish("1")
					// Felix, who rides, starts it as Vera does: the passenger is the co-driver, and the way is their job too
					// (the owner, 2 January 2027). Pace and lane are the driver's alone: her rules' scenes hold that.
					if mode == "no reply" {
						if calls.Load() != 1 || got["status"] != "unknown" || !strings.Contains(fmt.Sprint(got["text"]), "did not say") {
							t.Fatal(got, calls.Load())
						}
						return
					}
					if mode == "refused" {
						if calls.Load() != 0 || got["status"] != "refused" {
							t.Fatal(got, calls.Load())
						}
						return
					}
					if calls.Load() != 1 || got["status"] != "sent" {
						t.Fatal(got, calls.Load())
					}
					if mode == "repeat" {
						if r := wish("2"); r["status"] != "sent" || calls.Load() != 2 {
							t.Fatal(r, calls.Load())
						}
					}
					count := int(calls.Load())
					if count == 2 {
						if earlier := h.ended(t, 1, time.Second); !strings.HasPrefix(earlier[0], "unknown") {
							t.Fatal(earlier)
						}
					}
					switch mode {
					case "manual":
						set("RADIO_STOPPED", "AIR_OVERTAKEN")
					case "late":
						if later := h.ended(t, 1, 2*time.Second); !strings.HasPrefix(later[0], "unknown") {
							t.Fatal(later)
						}
						{
							set("RADIO_PLAYING", "AIR_CONFIRMED")
							l.look()
							h.ended(t, 1, time.Second)
						}
						return
					default:
						set("RADIO_PLAYING", "AIR_CONFIRMED")
					}
					l.look()
					later := h.ended(t, count, 2*time.Second)
					if mode == "manual" {
						if h.aloud() != "" || h.verdicts()[0] != core.VerdictOvertaken {
							t.Fatal(later, h.aloud())
						}
						return
					}
					if !strings.HasPrefix(later[count-1], "confirmed") || count == 2 && strings.HasPrefix(later[0], "confirmed") {
						t.Fatal(later)
					}
				})
			}
		})
	}
}

// A second clause is judged on its own evidence. The first is a request,
// the other merely asks whether the radio could be stopped.
func TestTwoClausesAndAChangeOfMind(t *testing.T) {
	for _, change := range []string{"question", "withdraw", "correct"} {
		t.Run(change, func(t *testing.T) {
			n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
			l, call, said, trace := gatedRadio(t, n)
			play := func(station string) map[string]any {
				return call("radio_play", map[string]any{"act": "request", "evidence": station, "station": station, dialoguegate.SaidTo: dialoguegate.AddressedHer})
			}
			said("Play Lake Radio. Can you stop it too?")
			if r := play("Lake Radio"); r["status"] != "sent" {
				t.Fatal(r, trace())
			}
			act, quote := "question", "Can you stop it too?"
			switch change {
			case "withdraw":
				said("Stop it.")
				act, quote = "request", "Stop it"
			case "correct":
				said("No, the other one. Play River Radio.")
				if r := play("River Radio"); r["status"] != "sent" || n.made("RadioPlay") != 2 {
					t.Fatal(r, trace())
				}
				n.set("RADIO_PLAYING", "")
				l.look()
				return
			}
			r := call("radio_stop", map[string]any{"act": act, "evidence": quote, dialoguegate.SaidTo: dialoguegate.AddressedHer})
			if (n.made("RadioStop") == 1) != (change == "withdraw") || n.made("RadioPlay") != 1 {
				t.Fatal(r, trace())
			}
			if change == "withdraw" && r["status"] != "done" {
				t.Fatal(r, trace())
			}
		})
	}
}
