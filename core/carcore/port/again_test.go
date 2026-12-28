package port

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"
)

const againLines = "    again: {while: {phase: [RADIO_STARTING]}, within_ms: 1200}\n"

// againPack is the test plugin with its reads alone, radio_now a read that may have to be asked again.
func againPack(t *testing.T, form, lines string) (*Pack, error) {
	t.Helper()
	d := readsOnly(t)
	at := filepath.Join(d, "nina", "tools.yaml")
	b, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "form: 2\n", form, 1)
	s = strings.Replace(s, "    read: true\n    deadline_ms: 500\n", "    read: true\n    deadline_ms: 500\n"+lines, 1)
	if !strings.Contains(s, lines) || !strings.Contains(s, form) {
		t.Fatal("the test's own change is not in tools.yaml")
	}
	if err := os.WriteFile(at, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return ReadPack(filepath.Join(d, "nina"))
}

// slowNode answers "not there yet" until its call number `there` (0: never).
type slowNode struct {
	mu    sync.Mutex
	calls int
	there int
	rows  int // of her log
	asked chan struct{}
}

func (n *slowNode) ask(ctx context.Context, _, rep proto.Message) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	n.mu.Lock()
	n.calls++
	phase := "RADIO_STARTING"
	if n.there > 0 && n.calls >= n.there {
		phase = "RADIO_PLAYING"
	}
	n.mu.Unlock()
	select {
	case n.asked <- struct{}{}:
	default:
	}
	m := rep.(*dynamicpb.Message)
	d := m.Descriptor().Fields().ByName("phase")
	m.Set(d, valueOf(enumValue(d.Enum(), phase)))
	return nil
}

func (n *slowNode) count() (calls, rows int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.calls, n.rows
}

func slowLife(t *testing.T, p *Pack, n *slowNode) *life {
	t.Helper()
	n.asked = make(chan struct{}, 100)
	a := &Agent{cfg: Config{Log: func(kind string, _ map[string]any) {
		if kind == "plugin_read" {
			n.mu.Lock()
			n.rows++
			n.mu.Unlock()
		}
	}}}
	l := &life{a: a, inst: Installed{Name: "slow", Title: "Slow"}, pack: p, ask: n.ask, shut: func() {}}
	l.ctx, l.close = context.WithCancel(context.Background())
	t.Cleanup(l.close)
	return l
}

func now(ctx context.Context, l *life) (string, string) {
	return l.call(ctx, l.pack.byName["radio_now"], nil)
}

// A read whose answer says "not there yet" is asked again here and not by her model: her tool's one answer is the last
// one, and one row in her log. CONTROL: the same plugin without again: gives the first answer, which is none.
func TestAReadThatIsNotThereYetIsAskedAgain(t *testing.T) {
	p, err := againPack(t, "form: 3\n", againLines)
	if err != nil {
		t.Fatal(err)
	}
	n := &slowNode{there: 3}
	if st, text := now(context.Background(), slowLife(t, p, n)); st != "ok" || !strings.Contains(text, "RADIO_PLAYING") {
		t.Errorf("%s %s", st, text)
	}
	if calls, rows := n.count(); calls != 3 || rows != 1 {
		t.Errorf("%d calls, %d rows", calls, rows)
	}
	if p, err = againPack(t, "form: 2\n", ""); err != nil {
		t.Fatal(err)
	}
	n = &slowNode{there: 3}
	if st, text := now(context.Background(), slowLife(t, p, n)); st != "ok" || !strings.Contains(text, "RADIO_STARTING") {
		t.Errorf("CONTROL: %s %s", st, text)
	}
	if calls, _ := n.count(); calls != 1 {
		t.Errorf("CONTROL: %d calls", calls)
	}
}

func TestAReadThatIsNeverThereEndsInItsTime(t *testing.T) {
	p, err := againPack(t, "form: 3\n", againLines)
	if err != nil {
		t.Fatal(err)
	}
	n, began := &slowNode{}, time.Now()
	st, text := now(context.Background(), slowLife(t, p, n))
	if st != "failed" || text != "Slow did not have the answer in time. Say so." {
		t.Errorf("%s %s", st, text)
	}
	if took := time.Since(began); took < 1200*time.Millisecond || took > 3*time.Second {
		t.Errorf("after %v", took)
	}
	if calls, rows := n.count(); calls < 2 || calls > 6 || rows != 1 {
		t.Errorf("%d calls, %d rows", calls, rows)
	}
}

// The person's turn is cut (a stop word, a barge-in: her dialogue ends the call's context), or the plugin's process
// goes: it ends at once and nothing is asked any more.
func TestAReadThatIsCutIsNotAskedAgain(t *testing.T) {
	p, err := againPack(t, "form: 3\n", againLines)
	if err != nil {
		t.Fatal(err)
	}
	for _, by := range []string{"the person", "its process"} {
		n := &slowNode{}
		l := slowLife(t, p, n)
		ctx, cut := context.WithCancel(context.Background())
		defer cut()
		done := make(chan string, 1)
		go func() { st, _ := now(ctx, l); done <- st }()
		<-n.asked
		began := time.Now()
		if by == "the person" {
			cut()
		} else {
			l.end()
		}
		select {
		case st := <-done:
			if st == "ok" || time.Since(began) > againEvery {
				t.Errorf("%s: %s after %v", by, st, time.Since(began))
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: it goes on", by)
		}
		was, _ := n.count()
		time.Sleep(2 * againEvery)
		if is, _ := n.count(); is != was {
			t.Errorf("%s: asked %d times more", by, is-was)
		}
	}
}

// Two at once stand side by side, and while one waits another tool of the same plugin answers.
func TestTwoReadsThatWaitDoNotWaitForEachOther(t *testing.T) {
	p, err := againPack(t, "form: 3\n", againLines)
	if err != nil {
		t.Fatal(err)
	}
	slow := &slowNode{}
	quick := &slowNode{there: 2}
	l := slowLife(t, p, slow)
	type first struct{}
	l.ask = func(ctx context.Context, req, rep proto.Message) error {
		switch {
		case req.ProtoReflect().Descriptor().Name() == "RadioList":
			return nil
		case ctx.Value(first{}) != nil:
			return slow.ask(ctx, req, rep)
		}
		return quick.ask(ctx, req, rep)
	}
	done := make(chan string, 1)
	go func() { st, _ := now(context.WithValue(context.Background(), first{}, true), l); done <- st }()
	select {
	case <-slow.asked:
	case <-time.After(5 * time.Second):
		t.Fatal("the first was never asked")
	}
	began := time.Now()
	if st, _ := l.call(context.Background(), p.byName["radio_stations"], nil); st != "ok" || time.Since(began) > againEvery {
		t.Errorf("another tool: %s after %v", st, time.Since(began))
	}
	if st, text := now(context.Background(), l); st != "ok" || !strings.Contains(text, "RADIO_PLAYING") {
		t.Errorf("the second: %s %s", st, text)
	}
	select {
	case st := <-done:
		t.Fatalf("the first ended before the second: %s", st)
	default:
	}
	if st := <-done; st != "failed" {
		t.Errorf("the first: %s", st)
	}
}

// A call that fails is not asked again: its process is away, or does not answer.
func TestAReadThatFailsIsNotAskedAgain(t *testing.T) {
	p, err := againPack(t, "form: 3\n", againLines)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	l := slowLife(t, p, &slowNode{})
	l.ask = func(context.Context, proto.Message, proto.Message) error { calls++; return errors.New("no answer") }
	if st, text := now(context.Background(), l); st != "failed" || text != "Slow did not answer. Say so." || calls != 1 {
		t.Errorf("%s %s after %d calls", st, text, calls)
	}
}

func TestAgainIsReadStrictly(t *testing.T) {
	for _, c := range []struct{ name, form, lines, want string }{
		{"an older form", "form: 2\n", againLines, "radio_now: again is of form 3, and the pack says form 2"},
		{"no form", "", againLines, "radio_now: again is of form 3, and the pack says form 0"},
		{"no such value", "form: 3\n", "    again: {while: {phase: [RADIO_DREAMING]}, within_ms: 1200}\n", `again.while: phase has no value "RADIO_DREAMING"`},
		{"no such field", "form: 3\n", "    again: {while: {mood: [X]}, within_ms: 1200}\n", `has no enum field "mood"`},
		{"nothing named", "form: 3\n", "    again: {within_ms: 1200}\n", "again.while: it names no field"},
		{"no longer than one call", "form: 3\n", "    again: {while: {phase: [RADIO_STARTING]}, within_ms: 500}\n", "again.within_ms more than its deadline_ms, to 30000"},
		{"too long", "form: 3\n", "    again: {while: {phase: [RADIO_STARTING]}, within_ms: 30001}\n", "again.within_ms more than its deadline_ms, to 30000"},
	} {
		if _, err := againPack(t, c.form, c.lines); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q in %v", c.name, c.want, err)
		}
	}
	d := changed(t, "nina/tools.yaml", "    description: Stop the radio.\n", "    description: Stop the radio.\n    again: {while: {reason: [PLUGIN_OK]}, within_ms: 2000}\n")
	if _, err := ReadPack(filepath.Join(d, "nina")); err == nil || !strings.Contains(err.Error(), "radio_stop: again: is for a tool that only reads") {
		t.Errorf("a deed: %v", err)
	}
}
