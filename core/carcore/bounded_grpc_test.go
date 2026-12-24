//go:build grpc

package carcore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// IN HER CORE: her events' file is the bounded one. A home whose events' file an older core left past the bound: after
// her start the old lines are set aside and her own events begin a new file that is within the bound.
func TestHerCoreWritesHerEventsWithinTheBound(t *testing.T) {
	home := startHome(t)
	if err := os.MkdirAll(filepath.Dir(EventsPath(home)), 0o700); err != nil {
		t.Fatal(err)
	}
	var old strings.Builder
	for n := 0; old.Len() < 9000; n++ {
		fmt.Fprintf(&old, `{"ev":"old","n":%d}`+"\n", n)
	}
	if err := os.WriteFile(EventsPath(home), []byte(old.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t), EventsBound: 8000})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	var now string
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		b, _ := os.ReadFile(EventsPath(home))
		if now = string(b); strings.Contains(now, `"ev":"ready"`) {
			break
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("her core did not end in 10 s")
	}
	if !strings.Contains(now, `"ev":"ready"`) || strings.Contains(now, `"ev":"old"`) {
		t.Errorf("her events' file after her start: %.300q; want her own events and none of the old ones", now)
	}
	if set, _ := os.ReadFile(EventsPath(home) + ".1"); string(set) != old.String() {
		t.Errorf("the old lines set aside: %d bytes, want the %d that were there", len(set), old.Len())
	}
	if a := sizeOf(EventsPath(home)); a > 8000 {
		t.Errorf("her events' file has %d bytes; the limit given is 8000", a)
	}
}
