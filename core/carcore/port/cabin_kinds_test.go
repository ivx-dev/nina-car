package port

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/nina-ai-dev/nina-core/core"
)

// THE CABIN PLUGIN'S OWN PACKAGE THROUGH HER PORT, on the real image: what each thing it lists is to her rules, and what becomes of a
// call that names one, several, none or one it does not have. Its node is the test's, and says that everything can move. CAR_CABIN_PLUGIN:
// the plugin's folder as installed, later than 0.4.9, read where it is (a private plugin, never copied here).
func TestTheCabinThroughThePort(t *testing.T) {
	dir := os.Getenv("CAR_CABIN_PLUGIN")
	if dir == "" {
		t.Skip("CAR_CABIN_PLUGIN not set")
	}
	windows := []string{"driver's window", "passenger's window", "rear left window", "rear right window", "front windows", "rear windows", "all windows", "roof"}
	doors := []string{"driver's door", "passenger's door", "rear left door", "rear right door", "all doors", "trunk", "hood"}
	var calls []string
	fill := func(m protoreflect.Message) {
		f := m.Descriptor().Fields().ByName("openings")
		l := m.Mutable(f).List()
		for _, name := range append(slices.Clone(windows), append(doors, "glove box")...) { // the last: one that its package says nothing of
			el := l.NewElement().Message()
			fs := el.Descriptor().Fields()
			el.Set(fs.ByName("name"), protoreflect.ValueOfString(name))
			for _, way := range []protoreflect.Name{"open_reach", "close_reach"} {
				el.Set(fs.ByName(way), valueOf(enumValue(fs.ByName(way).Enum(), "CABIN_FREE")))
			}
			el.Set(fs.ByName("deed"), valueOf(enumValue(fs.ByName("deed").Enum(), "CABIN_DEED_CONFIRMED")))
			l.Append(protoreflect.ValueOfMessage(el))
		}
	}
	ask := func(_ context.Context, req, rep proto.Message) error {
		q, m := req.ProtoReflect(), rep.(*dynamicpb.Message)
		state := protoreflect.Message(m)
		if f := q.Descriptor().Fields().ByName("opening"); f != nil {
			calls = append(calls, string(q.Descriptor().Name())+" "+q.Get(f).String())
			r := m.Descriptor().Fields().ByName("reason")
			m.Set(r, valueOf(enumValue(r.Enum(), "PLUGIN_OK")))
			for i := range m.Descriptor().Fields().Len() { // its answer has its state
				if f := m.Descriptor().Fields().Get(i); f.Message() != nil && f.Message().Fields().ByName("openings") != nil {
					fill(m.Mutable(f).Message())
				}
			}
			return nil
		}
		fill(state)
		return nil
	}
	root := t.TempDir()
	if err := os.Symlink(dir, filepath.Join(root, "cabin-management")); err != nil {
		t.Fatal(err)
	}
	l, h, why := lifeWith(t, ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, root)
	if l == nil {
		t.Fatal(why)
	}
	car := core.CarParked
	h.k.Cfg.Car = func() string { return car }
	call := func(tool, what string) (bool, string) {
		before := len(calls)
		st, text := l.a.Call(context.Background(), tool, map[string]any{"opening": what})
		t.Logf("%-8s %-11s %-18q %s | %s", car, tool, what, st, text)
		return len(calls) > before, text
	}
	for _, car = range []string{core.CarParked, core.CarDriving} {
		for _, what := range windows {
			if went, _ := call("cabin_open", what); !went {
				t.Errorf("%s: %s is a window, and is not opened", car, what)
			}
		}
		for _, what := range doors {
			if went, _ := call("cabin_open", what); went != (car == core.CarParked) {
				t.Errorf("%s: %s is a door: opened %v", car, what, went)
			}
		}
		for what, want := range map[string]string{"everything": `has no "everything". It has: driver's window`, "": "none was said", "moonroof": `has no "moonroof"`,
			"glove box": `does not say what kind of thing "glove box" is`} {
			if went, text := call("cabin_open", what); went || !strings.Contains(text, want) {
				t.Errorf("%s: %q: opened %v, %q", car, what, went, text)
			}
		}
	}
	// what a wish for later is about (carcore/later.go asks this)
	for what, want := range map[string]string{"driver's door": "door", "trunk": "door", "roof": "window", "all windows": "window", "": "opening", "moonroof": "", "glove box": ""} {
		if _, class, ok := l.a.DeedOf("cabin_open", map[string]any{"opening": what}); class != want || ok != (want != "") {
			t.Errorf("a wish about %q: %q %v, want %q", what, class, ok, want)
		}
	}
}
