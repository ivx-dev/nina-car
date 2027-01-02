package port

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

// The first process has already filled its reply when the port loses it.
// Even a successful return can race with the next process answering.
func TestAReplyAlreadyInFlightWhenThePluginRestarts(t *testing.T) {
	for _, again := range []bool{false, true} {
		form, lines := "form: 2\n", ""
		if again {
			form, lines = "form: 3\n", againLines
		}
		pack, err := againPack(t, form, lines)
		if err != nil {
			t.Fatal(err)
		}
		old := &slowNode{there: 1}
		first := slowLife(t, pack, old)
		ready, release := make(chan struct{}), make(chan struct{})
		first.ask = func(ctx context.Context, req, rep proto.Message) error {
			err := old.ask(ctx, req, rep)
			close(ready)
			<-release
			return err
		}
		late := make(chan string, 1)
		go func() { s, words := now(context.Background(), first); late <- s + " " + words }()
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("no question")
		}
		first.end()
		next := &slowNode{there: 1}
		second := slowLife(t, pack, next)
		s, words := now(context.Background(), second)
		close(release)
		if s != "ok" || !strings.Contains(words, "RADIO_PLAYING") {
			t.Fatalf("new process: %s %s", s, words)
		}
		select {
		case got := <-late:
			if !strings.HasPrefix(got, "failed ") || strings.Contains(got, "RADIO_PLAYING") {
				t.Errorf("again %v, accepted a stale reply: %s", again, got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("lost the old caller")
		}
		for _, n := range []*slowNode{old, next} {
			if calls, rows := n.count(); calls != 1 || rows != 1 {
				t.Errorf("%d calls, %d log entries", calls, rows)
			}
		}
	}
}
