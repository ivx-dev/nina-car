//go:build grpc

package carcore

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// THE PLACE IS REACHED LONG AFTER THE LAST WORD, AND SHE SLEEPS (the stand of 1 January: three drives, the question dropped): with
// her real dialogue, asleep, a plain note is not said, and the question about a wish for later is, and she is awake for its answer.
func TestSheWakesToAskAboutAWishForLater(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Do you still want it?"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(srv.Close)
	home := carHome(t, srv.URL+"/v1/chat/completions", "")
	dir, err := os.MkdirTemp("/tmp", "nla") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + filepath.Join(dir, "core.sock"), Rules: []string{shipped(t, true)}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	// how often her events (their words are held) have a line with all of these
	count := func(has ...string) (n int) {
		b, _ := os.ReadFile(EventsPath(home))
		for _, l := range strings.Split(string(b), "\n") {
			if !slices.ContainsFunc(has, func(h string) bool { return !strings.Contains(l, h) }) {
				n++
			}
		}
		return n
	}
	if err := car.D.Do("sleep", ""); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); car.D.Status().Awake && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
	}
	if car.D.Status().Awake {
		t.Fatal("she does not sleep")
	}
	if err := car.D.NoteKey("x", "important", "a plain remark"); err != nil { // the control: what the question was until now
		t.Fatal(err)
	}
	wait := func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(15 * time.Second); !is(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("not seen: " + what)
			}
		}
	}
	wait("the control: a plain note is dropped asleep", func() bool { return count(`"ev":"note_filtered"`) == 1 })
	askAwake(car.D, laterNote, "the wish for later", func(err error) { t.Error(err) })
	wait("her question's turn", func() bool { return count(`"ev":"turn"`, `"note":true`) == 1 })
	wait("her question said", func() bool { return count(`"ev":"reply_done"`) == 1 })
	if n := count(`"ev":"note_filtered"`); n != 1 {
		t.Errorf("%d notes dropped", n)
	}
	if !car.D.Status().Awake {
		t.Error("asked, and not awake for the answer")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
