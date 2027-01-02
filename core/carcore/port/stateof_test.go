package port

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Her host reads a plugin's state again and again (the car's faults): in its own words, by its fields' names, and without a
// row in her log for it. CONTROL: one that does not answer, is switched off or is not installed gives an error and no state.
func TestHerHostReadsAStateWithoutARow(t *testing.T) {
	var fails error
	l, h, why := lifeWith(t, func(_ context.Context, _, rep proto.Message) error {
		if m, is := rep.(protoreflect.Message); is && fails == nil {
			if f := m.Descriptor().Fields().ByName("phase"); f != nil {
				m.Set(f, protoreflect.ValueOfEnum(1))
			}
		}
		return fails
	}, nil, "testdata")
	if l == nil {
		t.Fatal(why)
	}
	count := func() (n int) {
		h.log.Read(context.Background(), 0, func(nlog.Event) error { n++; return nil })
		return n
	}
	name, before := l.inst.Name, count()
	b, err := h.a.StateOf(context.Background(), name)
	var is map[string]any
	if err != nil || json.Unmarshal(b, &is) != nil || is["phase"] == nil {
		t.Fatalf("%s %v", b, err)
	}
	if n := count(); n != before {
		t.Errorf("%d rows for one look", n-before)
	}
	if _, err := h.a.StateOf(context.Background(), "another"); err == nil {
		t.Error("not installed, and no error")
	}
	h.a.off = []string{name}
	if _, err := h.a.StateOf(context.Background(), name); err == nil {
		t.Error("switched off, and no error")
	}
	h.a.off, fails = nil, errors.New("no answer")
	if _, err := h.a.StateOf(context.Background(), name); err == nil {
		t.Error("no answer, and no error")
	}
}
